# Compose 插件已提供入口、Skiko、Kotlin、协程和序列化默认规则。
# 相对路径以本规则文件所在的 desktopApp 目录为基准；报告不进入分发目录。
-printmapping build/reports/proguard/release/mapping.txt
-printconfiguration build/reports/proguard/release/configuration.pro

# 抹除源文件名泄露（反编译工具与 AI 无法看到原始 .kt 文件名）
-renamesourcefileattribute ""

# 泛型签名、类层次关系与行号（彻底剥离 SourceFile 与 RuntimeVisibleAnnotations，杜绝 kotlin.Metadata 泄露原始符号）
-keepattributes Signature,InnerClasses,EnclosingMethod,LineNumberTable

# 激进混淆与包平坦化（彻底摧毁目录结构语义与 AST 上下文）
-repackageclasses "com.yuzhiqiang.antigravity.internal"
-allowaccessmodification
-overloadaggressively
-optimizationpasses 2
# ProGuard 7.10 的返回类型特化会把 kotlinx.coroutines.launch 的返回类型改写为 StandaloneCoroutine，产生 VerifyError 导致 release 启动即崩
-optimizations !method/specialization/returntype
# -overloadaggressively 会把同类字段重命名为同名，AtomicXxxFieldUpdater 按名反射时拿到错误类型的字段（atomicfu AtomicInt: Must be integer type），因此保留所有 volatile 字段名
-keepclassmembernames class * { volatile <fields>; }

# 聚合方法优化后产生不合法的 StackMap；保留裁剪与混淆，仅禁止该类及其成员优化。
-keep,allowshrinking,allowobfuscation class com.yuzhiqiang.antigravity.data.usage.UsageAggregator { *; }

# Room 数据库、DAO 及其生成类完整保留，防止内部 openDelegate、DAO 绑定和反射构造被重命名或裁减
-keep class * extends androidx.room.RoomDatabase { *; }
-keepclassmembers class * extends androidx.room.RoomDatabase { *; }
-keep class androidx.room.** { *; }
-keep class androidx.sqlite.** { *; }
-keep class com.yuzhiqiang.antigravity.data.activity.db.** { *; }

# bundled SQLite 通过 JNI 按类名/方法名链接。
-keepclasseswithmembernames,includedescriptorclasses class androidx.sqlite.driver.bundled.** {
    native <methods>;
}

# JDBC 服务发现与完整 SQLite 原生/反射驱动支持
-keep class org.sqlite.** { *; }
-dontwarn org.sqlite.**

# JNA 自身通过 JNI 查找 Java 成员，不能仅保留 native 方法。
# 不保留整个 jna-platform；平台接口和结构仅保留下方反射必需成员。
-keep class com.sun.jna.* { *; }
-keepclassmembers class * implements com.sun.jna.Library { public <methods>; }
-keepclassmembers class * extends com.sun.jna.Structure {
    public <fields>;
    public <init>(...);
    protected java.util.List getFieldOrder();
}
-keepclassmembers class * implements com.sun.jna.Callback { public <methods>; }
-keepclassmembers class * extends com.sun.jna.IntegerType { public <init>(...); }
-keepclassmembers class * extends com.sun.jna.PointerType { public <init>(...); }

# 运行时系统级性能与资源监控（Mach/Linux 原生 JNA 绑定）
-keep class com.yuzhiqiang.antigravity.ui.presentation.MachTaskBasicInfo { *; }
-keep interface com.yuzhiqiang.antigravity.ui.presentation.MacNativeLib { *; }
-keep interface com.yuzhiqiang.antigravity.ui.presentation.LinuxNativeLib { *; }

# Ktor 的 AtomicFU 字段、CIO 服务端引擎及实际运行时 JAR 声明的服务提供者。
-keepclassmembers class io.ktor.** { volatile <fields>; }
-keep class io.ktor.server.cio.** { *; }
-keep class io.ktor.server.engine.** { *; }
-dontwarn io.ktor.server.cio.**
-dontwarn io.ktor.server.engine.**
-keep interface io.ktor.client.HttpClientEngineContainer { *; }
-keep class * implements io.ktor.client.HttpClientEngineContainer { public <init>(); }
-keep interface io.ktor.server.config.ConfigLoader { *; }
-keep class * implements io.ktor.server.config.ConfigLoader { public <init>(); }
-keep interface io.ktor.serialization.kotlinx.KotlinxSerializationExtensionProvider { *; }
-keep class * implements io.ktor.serialization.kotlinx.KotlinxSerializationExtensionProvider { public <init>(); }
-keep interface org.slf4j.spi.SLF4JServiceProvider { *; }
-keep class * implements org.slf4j.spi.SLF4JServiceProvider { public <init>(); }

# kotlinx.serialization 序列化器反射与生成类支持
-keepclassmembers class * implements kotlinx.serialization.KSerializer {
    public static *** INSTANCE;
}
-keepclassmembers class * {
    @kotlinx.serialization.Serializable *;
}
-keepclassmembers class * implements kotlinx.serialization.internal.GeneratedSerializer {
    *;
}
-keepclassmembers class * {
    *** Companion;
}
-keepclasseswithmembers class * {
    kotlinx.serialization.KSerializer serializer(...);
}

# 领域模型收紧：仅保留 @Serializable 注解类的数据字段以确保 JSON 解析兼容，类名、辅助方法与非序列化逻辑全部混淆
-keepclassmembers @kotlinx.serialization.Serializable class com.yuzhiqiang.antigravity.domain.model.** {
    <fields>;
}

# 流式诊断以 simpleName 作为事件计数键，只固定名称，不保留无用成员。
-keepnames class com.yuzhiqiang.antigravity.domain.model.proxy.NeutralStreamChunk$*

# OkHttp 的可选 Android/TLS provider 与 GraalVM native image 分支；桌面使用 JDK TLS，不引入这些实现。
-dontwarn android.os.Build**
-dontwarn android.security.NetworkSecurityPolicy
-dontwarn android.net.ssl.SSLSockets
-dontwarn android.net.http.X509TrustManagerExtensions
-dontwarn android.util.Log
-dontwarn org.bouncycastle.jsse.**
-dontwarn org.conscrypt.**
-dontwarn org.openjsse.**
-dontwarn org.graalvm.**
-dontwarn com.oracle.svm.**

# Ktor 3.1.0 经 AtomicFU 变换后的 enclosing-method 元数据仍引用变换前签名。
# 仅忽略该协程类的元数据告警，不屏蔽 Ktor 其他缺失类/方法。
-dontwarn io.ktor.network.sockets.SocketBase$attachFor$1

# OkHttp 按类的相对路径读取 publicsuffixes.gz，沿用依赖自带的名称保留规则。
-keepnames class okhttp3.internal.publicsuffix.PublicSuffixDatabase

# JNA 的 ByReference.toString 通过反射调用 getValue，保持原生指针诊断可用。
-keepclassmembers class * extends com.sun.jna.ptr.ByReference { public *** getValue(); }

# JDK EnumMap/Enum.valueOf 通过反射读取 values；裁剪不能移除标准枚举入口。
-keepclassmembers enum * {
    public static **[] values();
    public static ** valueOf(java.lang.String);
}

# bundled SQLite 的 native 层以固定类名构造异常，Room 的正常建库流程也会捕获它。
-keep class androidx.sqlite.SQLiteException { public <init>(java.lang.String); }
