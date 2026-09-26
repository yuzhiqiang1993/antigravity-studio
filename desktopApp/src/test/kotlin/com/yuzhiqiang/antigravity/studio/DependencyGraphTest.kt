package com.yuzhiqiang.antigravity.studio

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.core.lifecycle.AppLifecycle
import com.yuzhiqiang.antigravity.data.activity.ActivityRepository
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.usage.UsageRepository
import com.yuzhiqiang.antigravity.di.engineModule
import com.yuzhiqiang.antigravity.di.uiModule
import com.yuzhiqiang.antigravity.proxy.activity.db.ActivityDatabaseManager
import com.yuzhiqiang.antigravity.proxy.activity.db.coreDatabaseModule
import com.yuzhiqiang.antigravity.session.data.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.session.domain.repository.SessionRepository
import com.yuzhiqiang.antigravity.session.ui.presentation.SessionViewModel
import com.yuzhiqiang.antigravity.ui.presentation.*
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import org.koin.dsl.koinApplication
import org.koin.dsl.module
import java.nio.file.Files
import kotlin.test.*

class DependencyGraphTest {
    @Test
    fun productionModulesResolveAllPagesWithOneRuntimeAndRepository() = runBlocking {
        val root = Files.createTempDirectory("studio-di-").toFile()
        AppLifecycle.resetForTesting()
        val app = koinApplication {
            modules(coreDatabaseModule, engineModule, uiModule, module {
                single { ConfigStore(root) }
                single { AccountStore(root) }
                single { UsageRepository(customRootDir = root, refreshPricingCatalog = false) }
                single<SessionRepository> { SessionRepositoryImpl(DefaultAppDispatchers(), customUserHome = root) }
            })
        }
        val pages = mutableListOf<ViewModel>()
        try {
            val runtime = app.koin.get<AppRuntime>()
            // Shell 构造会启动运行时，先关闭以隔离真实宿主、监听器和网络。
            runtime.closeAndJoin()
            val settings = app.koin.get<SettingsViewModel>()
            pages += settings
            pages += app.koin.get<AppShellViewModel>()
            pages += app.koin.get<UsageViewModel>()
            pages += app.koin.get<ActivityViewModel>()
            pages += app.koin.get<UpdateViewModel>()
            pages += app.koin.get<SessionViewModel>()
            pages += app.koin.get<HostViewModel>()
            pages += app.koin.get<AccountViewModel>()
            pages += app.koin.get<ModelViewModel>()
            assertSame(runtime, app.koin.get<AppRuntime>())
            assertSame(runtime.activityRepository, app.koin.get<ActivityRepository>())
            assertSame(runtime.activityRepository, settings.activityRepository)
            assertSame(runtime.updateDelegate, settings.updateDelegate)
            assertSame(ActivityDatabaseManager, app.koin.get<ActivityDatabaseManager>())
            assertFalse(runtime.proxyServer.isRunning.value)
            assertEquals(9, pages.size)
        } finally {
            pages.forEach { it.viewModelScope.cancel() }
            AppLifecycle.shutdown()
            app.close()
            AppLifecycle.resetForTesting()
            root.deleteRecursively()
        }
    }
}
