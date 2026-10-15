package com.yuzhiqiang.antigravity.data.usage

import com.yuzhiqiang.antigravity.contracts.app.usage.UsageRepository as UsageRepositoryContract
import com.yuzhiqiang.antigravity.contracts.port.ScannedUsageTarget
import com.yuzhiqiang.antigravity.contracts.port.UsageScanSnapshot
import com.yuzhiqiang.antigravity.contracts.port.UsageScannerPort
import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.core.platform.AppDataPaths
import com.yuzhiqiang.antigravity.domain.model.usage.ConversationUsageData
import com.yuzhiqiang.antigravity.domain.model.usage.CustomDateRange
import com.yuzhiqiang.antigravity.domain.model.usage.DeepUsageStats
import com.yuzhiqiang.antigravity.domain.model.usage.UsageTimeRange
import com.yuzhiqiang.antigravity.domain.model.usage.canonicalize
import com.yuzhiqiang.antigravity.core.concurrency.runCatchingCancellable
import com.yuzhiqiang.antigravity.domain.service.ModelIdentityRegistry
import com.yuzhiqiang.antigravity.logging.AppLog
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.decodeFromStream
import kotlinx.serialization.json.encodeToStream
import java.io.File
import java.time.Clock
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

private const val USAGE_DISK_CACHE_VERSION = 11

@Serializable
data class UsageSummaryCache(
    val version: Int = USAGE_DISK_CACHE_VERSION,
    val updatedAt: Long = 0L,
    val stats: DeepUsageStats = DeepUsageStats()
)

@Serializable
data class UsageDiskCache(
    val version: Int = USAGE_DISK_CACHE_VERSION,
    val updatedAt: Long = 0L,
    val sourceMtimes: Map<String, Long> = emptyMap(),
    val conversations: List<ConversationUsageData> = emptyList()
)

/**
 * 用量数据仓库。
 *
 * 增量检查点只在“成功读完当前目标”后推进；当前物理库存之外的旧目标会被
 * 删除，但扫描目录本身读取失败时会保护对应来源的旧数据，避免瞬时权限/锁问题
 * 被误判为用户删除了全部会话。
 */
class UsageRepository(
    val pricingService: PricingCatalogService = PricingCatalogService(),
    exchangeRateService: ExchangeRateService? = null,
    private val scanner: UsageScannerPort,
    private val customRootDir: File? = null,
    private val refreshPricingCatalog: Boolean = true,
    private val clock: Clock = Clock.systemUTC(),
    private val zoneIdProvider: () -> ZoneId = { ZoneId.systemDefault() },
    private val identityRegistryRevisionProvider: () -> Long = { 0L },
    private val identityRegistryProvider: () -> ModelIdentityRegistry = { ModelIdentityRegistry.empty() },
    private val coroutineScope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
) : UsageRepositoryContract {
    val exchangeRateService = exchangeRateService ?: ExchangeRateService(customRootDir = customRootDir)

    private val json = Json {
        prettyPrint = false
        ignoreUnknownKeys = true
        isLenient = true
        encodeDefaults = true
    }

    private val rootDir: File by lazy { customRootDir ?: AppDataPaths.rootDir() }
    private val cacheFile: File by lazy { File(rootDir, ".deep_stats_cache.json") }
    private val summaryCacheFile: File by lazy { File(rootDir, ".deep_stats_summary.json") }
    private val scanMutex = Mutex()
    private val initBarrier = CompletableDeferred<Unit>()

    private val _conversations = MutableStateFlow<List<ConversationUsageData>>(emptyList())
    val conversations: StateFlow<List<ConversationUsageData>> = _conversations.asStateFlow()
    private val sourceMtimes = mutableMapOf<String, Long>()
    private var diskCacheDirty = false
    private val aggregationMutex = Mutex()
    private var maxEntryTimestamp = -1L

    private val _usageStats = MutableStateFlow(DeepUsageStats())
    override val usageStats: StateFlow<DeepUsageStats> = _usageStats.asStateFlow()

    private val _isRefreshing = MutableStateFlow(false)
    override val isRefreshing: StateFlow<Boolean> = _isRefreshing.asStateFlow()

    private val _isInitialLoading = MutableStateFlow(true)
    override val isInitialLoading: StateFlow<Boolean> = _isInitialLoading.asStateFlow()

    private val _selectedTimeRange = MutableStateFlow(UsageTimeRange.CALENDAR_TODAY)
    override val selectedTimeRange: StateFlow<UsageTimeRange> = _selectedTimeRange.asStateFlow()

    private val _customDateRange = MutableStateFlow<CustomDateRange?>(null)
    override val customDateRange: StateFlow<CustomDateRange?> = _customDateRange.asStateFlow()

    private val _selectedSources = MutableStateFlow(setOf("all"))
    override val selectedSources: StateFlow<Set<String>> = _selectedSources.asStateFlow()
    private val aggregationRevision = java.util.concurrent.atomic.AtomicLong(0L)
    private val dataRevision = java.util.concurrent.atomic.AtomicLong(0L)

    private data class AggregationInput(
        val dataRevision: Long,
        val timeRange: UsageTimeRange,
        val customDateRange: CustomDateRange?,
        val selectedSources: Set<String>,
        val selectedModel: String?,
        val cnyRate: Double,
        val pricingRevision: Long,
        val identityRegistryRevision: Long,
        val zoneId: String,
        val localDate: LocalDate
    )

    private data class AggregationRequest(
        val input: AggregationInput,
        val conversations: List<ConversationUsageData>,
        val nowInstant: Instant,
        val zoneId: ZoneId
    )

    @Volatile
    private var lastAggregationInput: AggregationInput? = null
    private var lastAggregationAt = -1L

    private val _selectedModel = MutableStateFlow<String?>("all")
    override val selectedModel: StateFlow<String?> = _selectedModel.asStateFlow()

    init {
        coroutineScope.launch {
            try {
                loadDiskCache()
            } finally {
                initBarrier.complete(Unit)
            }
        }
    }

    /**
     * 切换时间范围：顶部选中状态立即生效，底部数据在后台异步极速聚合后顺滑刷新。
     */
    override suspend fun setTimeRange(timeRange: UsageTimeRange, customRange: CustomDateRange?) {
        initBarrier.await()
        val (rev, request) = aggregationMutex.withLock {
            _selectedTimeRange.value = timeRange
            _customDateRange.value = customRange
            aggregationRevision.incrementAndGet() to captureAggregationRequest()
        }
        AppLog.d("Usage/Repository") { "切换时间范围: $timeRange, customRange=$customRange, rev=$rev" }
        withContext(Dispatchers.Default) {
            if (rev != aggregationRevision.get()) return@withContext
            val stats = aggregate(request, isCancelled = { rev != aggregationRevision.get() })
            publishAggregation(rev, request, stats)
        }
        AppLog.i("Usage/Repository") { "时间范围切换完成: $timeRange, 当前总Token=${_usageStats.value.totalTokens}, 调用=${_usageStats.value.totalCalls}" }
    }

    /**
     * 切换数据来源筛选：顶部选中状态立即生效，底部数据在后台异步极速聚合后顺滑刷新。
     */
    override suspend fun setSelectedSources(sources: Set<String>) {
        initBarrier.await()
        val nextSources = if (sources.isEmpty()) setOf("all") else sources.toSet()
        val (rev, request) = aggregationMutex.withLock {
            _selectedSources.value = nextSources
            aggregationRevision.incrementAndGet() to captureAggregationRequest()
        }
        AppLog.d("Usage/Repository") { "切换数据来源: $nextSources, rev=$rev" }
        withContext(Dispatchers.Default) {
            if (rev != aggregationRevision.get()) return@withContext
            val stats = aggregate(request, isCancelled = { rev != aggregationRevision.get() })
            publishAggregation(rev, request, stats)
        }
        AppLog.i("Usage/Repository") { "数据来源切换完成: ${_selectedSources.value}, 聚合会话数=${_usageStats.value.totalConversations}" }
    }

    /**
     * 切换模型筛选：顶部选中状态立即生效，底部数据在后台异步极速聚合后顺滑刷新。
     */
    override suspend fun setSelectedModel(model: String?) {
        initBarrier.await()
        val nextModel = if (model.isNullOrBlank() || model == "all") "all" else model
        val (rev, request) = aggregationMutex.withLock {
            _selectedModel.value = nextModel
            aggregationRevision.incrementAndGet() to captureAggregationRequest()
        }
        AppLog.d("Usage/Repository") { "切换模型筛选: $nextModel, rev=$rev" }
        withContext(Dispatchers.Default) {
            if (rev != aggregationRevision.get()) return@withContext
            val stats = aggregate(request, isCancelled = { rev != aggregationRevision.get() })
            publishAggregation(rev, request, stats)
        }
        AppLog.i("Usage/Repository") { "模型筛选切换完成: $nextModel, 当前总Token=${_usageStats.value.totalTokens}, 调用=${_usageStats.value.totalCalls}" }
    }

    override suspend fun refresh(force: Boolean): Result<DeepUsageStats> {
        initBarrier.await()
        return scanMutex.withLock {
            withContext(Dispatchers.IO) {
            val startMs = System.currentTimeMillis()
            AppLog.i("Usage/Repository") { "开始刷新用量统计 (force=$force, 当前已缓存会话=${_conversations.value.size})" }
            _isRefreshing.value = true
            try {
                if (refreshPricingCatalog) {
                    val priceStartMs = System.currentTimeMillis()
                    // 价格目录与权威汇率并行拉取，失败/超时不应阻断本地 Token 统计与即时呈现
                    val (priceResult, _) = coroutineScope {
                        val priceDeferred = async {
                            runCatchingCancellable {
                                kotlinx.coroutines.withTimeoutOrNull(5.seconds) {
                                    pricingService.refreshCatalog(force = force)
                                }
                            }
                        }
                        val rateDeferred = async {
                            runCatchingCancellable {
                                kotlinx.coroutines.withTimeoutOrNull(5.seconds) {
                                    exchangeRateService.refreshRate(force = force)
                                }
                            }
                        }
                        priceDeferred.await() to rateDeferred.await()
                    }
                    AppLog.d("Usage/Repository") { "价格目录与权威汇率并行刷新尝试完毕 (耗时=${System.currentTimeMillis() - priceStartMs}ms, 结果=${priceResult.getOrNull()}, 汇率=${exchangeRateService.currentUsdToCny()})" }
                }

                val snapshotStartMs = System.currentTimeMillis()
                val snapshot = scanner.discoverSnapshot()
                val targets = snapshot.targets
                val currentKeys = targets.mapTo(mutableSetOf()) { sourceKey(it.appSource, it.conversationId) }
                val cachedConversationKeys = _conversations.value.mapTo(mutableSetOf()) {
                    sourceKey(it.appSource, it.conversationId)
                }
                val changedTargets = targets.filter { target ->
                    val key = sourceKey(target.appSource, target.conversationId)
                    force || key !in cachedConversationKeys || sourceMtimes[key] != target.lastModified
                }
                AppLog.d("Usage/Repository") { "扫描发现目标完成: 发现总数=${targets.size}, 待增量/全量解析数=${changedTargets.size}, 发现耗时=${System.currentTimeMillis() - snapshotStartMs}ms" }

                val cachedByKey = if (force) {
                    emptyMap()
                } else {
                    _conversations.value.associateBy { sourceKey(it.appSource, it.conversationId) }
                }
                val parseStartMs = System.currentTimeMillis()
                val parsed = scanner.parseConversationResults(changedTargets, cachedByKey)
                val freshByKey = parsed.conversations.associate {
                    val canonical = it.canonicalize()
                    sourceKey(canonical.appSource, canonical.conversationId) to canonical
                }
                val incompleteSources = snapshot.incompleteSources
                AppLog.d("Usage/Repository") { "目标解析完成: 成功解析=${parsed.successfulKeys.size}, 失败=${parsed.failedKeys.size}, 解析耗时=${System.currentTimeMillis() - parseStartMs}ms" }

                val previousConversations = _conversations.value
                val previousSourceMtimes = sourceMtimes.toMap()
                val merged = previousConversations
                    .filter { conversation ->
                        val key = sourceKey(conversation.appSource, conversation.conversationId)
                        val sourceIsProtected = normalizeSource(conversation.appSource) in incompleteSources
                        (key in currentKeys || sourceIsProtected) && key !in parsed.successfulKeys
                    }
                    .toMutableList()
                merged += freshByKey.values
                val conversationsChanged = merged != previousConversations
                if (conversationsChanged) {
                    val nextMaxEntryTimestamp = findMaxEntryTimestamp(merged)
                    aggregationMutex.withLock {
                        _conversations.value = merged
                        maxEntryTimestamp = nextMaxEntryTimestamp
                        dataRevision.incrementAndGet()
                    }
                }

                updateSourceMtimes(
                    targets = targets,
                    currentKeys = currentKeys,
                    successfulKeys = parsed.successfulKeys,
                    retryKeys = parsed.retryKeys,
                    snapshot = snapshot
                )
                val checkpointsChanged = sourceMtimes != previousSourceMtimes
                val cacheStateChanged = conversationsChanged || checkpointsChanged
                if (cacheStateChanged) {
                    diskCacheDirty = true
                }
                if (diskCacheDirty || !cacheFile.isFile) {
                    diskCacheDirty = !saveDiskCache(merged, sourceMtimes)
                }

                val (shouldAggregate, rev, request) = aggregationMutex.withLock {
                    val currentRequest = captureAggregationRequest()
                    val shouldRecompute = force || conversationsChanged || requiresClockRefresh(currentRequest.input) ||
                            currentRequest.nowInstant.toEpochMilli() < lastAggregationAt ||
                            maxEntryTimestamp >= lastAggregationAt ||
                            lastAggregationInput == null || lastAggregationInput != currentRequest.input
                    Triple(
                        shouldRecompute,
                        if (shouldRecompute) aggregationRevision.incrementAndGet() else aggregationRevision.get(),
                        currentRequest
                    )
                }
                val stats = if (shouldAggregate) {
                    val computed = aggregate(request, isCancelled = { rev != aggregationRevision.get() })
                    if (publishAggregation(rev, request, computed)) computed else _usageStats.value
                } else {
                    _usageStats.value
                }
                val totalCostMs = System.currentTimeMillis() - startMs
                AppLog.i("Usage/Repository") { "用量刷新全流程完成! 总耗时=${totalCostMs}ms, 最终会话总数=${merged.size}, 当前时间范围(${_selectedTimeRange.value})聚合Token=${stats.totalTokens}, 调用=${stats.totalCalls}, 是否重新聚合=${shouldAggregate}" }
                Result.success(stats)
            } catch (error: Exception) {
                AppLog.e("Usage/Repository", error) { "用量刷新流程发生异常: ${error.message}" }
                Result.failure(error)
            } finally {
                _isRefreshing.value = false
                _isInitialLoading.value = false
            }
        }
    }
}

    override suspend fun recomputeStats() {
        initBarrier.await()
        val (rev, request) = aggregationMutex.withLock {
            aggregationRevision.incrementAndGet() to captureAggregationRequest()
        }
        withContext(Dispatchers.Default) {
            if (rev != aggregationRevision.get()) return@withContext
            val stats = aggregate(request, isCancelled = { rev != aggregationRevision.get() })
            publishAggregation(rev, request, stats)
        }
    }

    private fun aggregate(
        request: AggregationRequest,
        isCancelled: (() -> Boolean)? = null
    ): DeepUsageStats = UsageAggregator.aggregate(
        conversations = request.conversations,
        pricingService = pricingService,
        timeRange = request.input.timeRange,
        customDateRange = request.input.customDateRange,
        selectedSources = request.input.selectedSources,
        selectedModel = request.input.selectedModel,
        zoneId = request.zoneId,
        nowInstant = request.nowInstant,
        cnyRate = request.input.cnyRate,
        identityRegistry = identityRegistryProvider(),
        isCancelled = isCancelled
    )

    private fun captureAggregationRequest(): AggregationRequest {
        val nowInstant = clock.instant()
        val zoneId = zoneIdProvider()
        return AggregationRequest(
            input = AggregationInput(
                dataRevision = dataRevision.get(),
                timeRange = _selectedTimeRange.value,
                customDateRange = _customDateRange.value,
                selectedSources = _selectedSources.value.toSet(),
                selectedModel = _selectedModel.value,
                cnyRate = exchangeRateService.currentUsdToCny(),
                pricingRevision = pricingService.stateRevision,
                identityRegistryRevision = identityRegistryRevisionProvider(),
                zoneId = zoneId.id,
                localDate = nowInstant.atZone(zoneId).toLocalDate()
            ),
            conversations = _conversations.value,
            nowInstant = nowInstant,
            zoneId = zoneId
        )
    }

    private fun requiresClockRefresh(input: AggregationInput): Boolean = when (input.timeRange) {
        UsageTimeRange.ROLLING_24H,
        UsageTimeRange.ROLLING_7D,
        UsageTimeRange.ROLLING_14D,
        UsageTimeRange.ROLLING_30D -> true

        UsageTimeRange.CUSTOM -> {
            val range = input.customDateRange
            range == null || range.followNow || range.endDate.isBlank()
        }

        else -> false
    }

    private suspend fun publishAggregation(
        revision: Long,
        request: AggregationRequest,
        stats: DeepUsageStats
    ): Boolean {
        val published = aggregationMutex.withLock {
            val currentInput = captureAggregationRequest().input
            if (revision != aggregationRevision.get() || request.input != currentInput) {
                false
            } else {
                _usageStats.value = stats
                lastAggregationInput = request.input
                lastAggregationAt = stats.generatedAt
                true
            }
        }
        if (published) {
            saveSummaryCache(stats)
        }
        return published
    }

    private fun loadSummaryCache() {
        try {
            if (!summaryCacheFile.exists()) return
            val startMs = System.currentTimeMillis()
            @OptIn(ExperimentalSerializationApi::class)
            val summary = java.io.FileInputStream(summaryCacheFile).buffered(8192).use { stream ->
                json.decodeFromStream<UsageSummaryCache>(stream)
            }
            if (summary.version == USAGE_DISK_CACHE_VERSION && summary.stats.totalTokens > 0L) {
                _usageStats.value = summary.stats
                _isInitialLoading.value = false
                AppLog.i("Usage/Repository") { "秒级恢复摘要快照成功 (Summary-First): 耗时=${System.currentTimeMillis() - startMs}ms, 初始Token=${summary.stats.totalTokens}" }
            }
        } catch (error: Exception) {
            AppLog.w("Usage/Repository") { "读取摘要快照失败: ${error.message}" }
        }
    }

    private fun saveSummaryCache(stats: DeepUsageStats) {
        if (stats.totalTokens <= 0L) return
        try {
            val summary = UsageSummaryCache(
                version = USAGE_DISK_CACHE_VERSION,
                updatedAt = System.currentTimeMillis(),
                stats = stats
            )
            @OptIn(ExperimentalSerializationApi::class)
            AtomicFileWriter.writeStream(
                target = summaryCacheFile,
                permissionPolicy = AtomicFileWriter.PermissionPolicy.OWNER_ONLY
            ) { output ->
                json.encodeToStream(UsageSummaryCache.serializer(), summary, output)
            }
        } catch (_: Exception) {
            // 摘要缓存属于软加速，写入失败不阻断流程
        }
    }

    private fun findMaxEntryTimestamp(conversations: List<ConversationUsageData>): Long =
        conversations.maxOfOrNull { conversation ->
            conversation.entries.maxOfOrNull { it.epochMillis } ?: -1L
        } ?: -1L

    private fun updateSourceMtimes(
        targets: List<ScannedUsageTarget>,
        currentKeys: Set<String>,
        successfulKeys: Set<String>,
        retryKeys: Set<String>,
        snapshot: UsageScanSnapshot
    ) {
        val incompleteSources = snapshot.incompleteSources
        val targetByKey = targets.associateBy { sourceKey(it.appSource, it.conversationId) }

        // 已完整扫描的来源可以安全清除不再存在的会话 checkpoint；不完整来源必须保留。
        for (key in sourceMtimes.keys.toList()) {
            val source = key.substringBefore(':')
            val mayPrune = source !in incompleteSources
            if (mayPrune && key !in currentKeys) sourceMtimes.remove(key)
        }

        // 只有成功解析的目标才推进 mtime。失败目标保留旧 mtime（若有），下轮会重试。
        for (key in successfulKeys) {
            if (key in retryKeys) continue
            targetByKey[key]?.let { sourceMtimes[key] = it.lastModified }
        }
    }

    private suspend fun loadDiskCache() = withContext(Dispatchers.IO) {
        // 1. 优先秒级恢复轻量摘要缓存（Summary-First 模式，无需反序列化 35MB 原始明细即可秒级出图）
        loadSummaryCache()

        try {
            if (!cacheFile.exists()) {
                AppLog.d("Usage/Repository") { "未发现本地磁盘用量缓存: ${cacheFile.absolutePath}" }
                return@withContext
            }
            val startMs = System.currentTimeMillis()
            @OptIn(ExperimentalSerializationApi::class)
            val cache = java.io.FileInputStream(cacheFile).buffered(65536).use { stream ->
                json.decodeFromStream<UsageDiskCache>(stream)
            }
            if (cache.version != USAGE_DISK_CACHE_VERSION) {
                // 旧归一化结果不可逆；留存副本供缺失原始文件时核对，再从原始数据重建。
                val backup = File(cacheFile.parentFile, "${cacheFile.name}.v${cache.version}.bak")
                if (!backup.exists()) cacheFile.copyTo(backup)
                diskCacheDirty = true
                AppLog.d("Usage/Repository") { "磁盘用量缓存版本过期 (cache.version=${cache.version}, current=$USAGE_DISK_CACHE_VERSION), 忽略旧缓存" }
                return@withContext
            }
            val restoredConversations = cache.conversations
                .distinctBy { sourceKey(it.appSource, it.conversationId) }
                .map { it.canonicalize() }
            val request = aggregationMutex.withLock {
                _conversations.value = restoredConversations
                maxEntryTimestamp = findMaxEntryTimestamp(restoredConversations)
                if (restoredConversations.isNotEmpty()) {
                    dataRevision.incrementAndGet()
                }
                captureAggregationRequest()
            }
            sourceMtimes.clear()
            sourceMtimes.putAll(cache.sourceMtimes)
            val stats = aggregate(request)
            publishAggregation(aggregationRevision.get(), request, stats)
            diskCacheDirty = false
            if (_conversations.value.isNotEmpty()) {
                _isInitialLoading.value = false
            }
            AppLog.i("Usage/Repository") { "成功流式恢复本地用量磁盘缓存: 会话数=${_conversations.value.size}, 缓存版本=${cache.version}, 耗时=${System.currentTimeMillis() - startMs}ms, 初始Token=${_usageStats.value.totalTokens}" }
        } catch (error: Exception) {
            diskCacheDirty = true
            AppLog.w("Usage/Repository", error) { "读取本地用量磁盘缓存失败 (将回退至冷扫描): ${error.message}" }
        }
    }

    private fun saveDiskCache(
        conversations: List<ConversationUsageData>,
        mtimes: Map<String, Long>
    ): Boolean {
        try {
            val startMs = System.currentTimeMillis()
            val cache = UsageDiskCache(
                version = USAGE_DISK_CACHE_VERSION,
                updatedAt = System.currentTimeMillis(),
                sourceMtimes = mtimes.toMap(),
                conversations = conversations
            )
            @OptIn(ExperimentalSerializationApi::class)
            val writeResult = AtomicFileWriter.writeStream(
                target = cacheFile,
                permissionPolicy = AtomicFileWriter.PermissionPolicy.OWNER_ONLY
            ) { output ->
                json.encodeToStream(UsageDiskCache.serializer(), cache, output)
            }
            if (writeResult.isSuccess) {
                AppLog.d("Usage/Repository") { "流式持久化用量磁盘缓存成功: 会话数=${conversations.size}, 耗时=${System.currentTimeMillis() - startMs}ms" }
                return true
            } else {
                AppLog.w("Usage/Repository", writeResult.exceptionOrNull()) { "持久化用量磁盘缓存失败: ${writeResult.exceptionOrNull()?.message}" }
            }
        } catch (error: Exception) {
            AppLog.w("Usage/Repository", error) { "持久化用量磁盘缓存失败: ${error.message}" }
        }
        return false
    }

    private fun sourceKey(appSource: String, conversationId: String): String =
        "${normalizeSource(appSource)}:$conversationId"

    private fun normalizeSource(source: String): String = when (source.trim().lowercase()) {
        "app" -> "standalone"
        "ide", "standalone", "cli" -> source.trim().lowercase()
        else -> source.trim().lowercase().ifBlank { "ide" }
    }
}
