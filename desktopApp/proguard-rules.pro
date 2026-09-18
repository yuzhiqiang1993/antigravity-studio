# Compose 插件已提供入口、Skiko、Kotlin、协程和序列化默认规则。
# 相对路径以本规则文件所在的 desktopApp 目录为基准；报告不进入分发目录。
-printmapping build/reports/proguard/release/mapping.txt
-printconfiguration build/reports/proguard/release/configuration.pro

# 泛型、序列化/JNA 注解、内部类关系及可还原堆栈的行号。
-keepattributes Signature,*Annotation*,InnerClasses,EnclosingMethod,SourceFile,LineNumberTable

# Room JVM 默认 factory 通过数据库类名定位 *_Impl 并反射调用无参构造。
-keep class * extends androidx.room.RoomDatabase { <init>(); }

# bundled SQLite 通过 JNI 按类名/方法名链接。
-keepclasseswithmembernames,includedescriptorclasses class androidx.sqlite.driver.bundled.** {
    native <methods>;
}

# JDBC 服务发现与显式 Class.forName；原生层还会访问 DB 字段和 Java 回调。
-keep class org.sqlite.JDBC { public <init>(); }
-keep class org.sqlite.core.NativeDB { *; }
-keep class org.sqlite.core.DB { *; }
-keep class org.sqlite.core.DB$* { *; }
-keep class org.sqlite.Function { *; }
-keep class org.sqlite.Function$* { *; }
-keep class org.sqlite.Collation { *; }
-keep class org.sqlite.BusyHandler { *; }
-keep class org.sqlite.ProgressHandler { *; }
# JDBC 元数据使用相对类路径读取 sqlite-jdbc.properties。
-keepnames class org.sqlite.jdbc3.JDBC3DatabaseMetaData

# JNA 自身通过 JNI 查找 Java 成员，不能仅保留 native 方法。
# 不保留整个 jna-platform；平台接口和结构仅保留下方反射必需成员。
-keep class com.sun.jna.* { *; }
-keepclassmembers class * implements com.sun.jna.Library { public <methods>; }
-keepclassmembers class * extends com.sun.jna.Structure {
    public <fields>;
    public <init>(...);
}
-keepclassmembers class * implements com.sun.jna.Callback { public <methods>; }
-keepclassmembers class * extends com.sun.jna.IntegerType { public <init>(...); }
-keepclassmembers class * extends com.sun.jna.PointerType { public <init>(...); }

# Ktor 的 AtomicFU 字段及实际运行时 JAR 声明的服务提供者。
-keepclassmembers class io.ktor.** { volatile <fields>; }
-keep interface io.ktor.client.HttpClientEngineContainer { *; }
-keep class * implements io.ktor.client.HttpClientEngineContainer { public <init>(); }
-keep interface io.ktor.server.config.ConfigLoader { *; }
-keep class * implements io.ktor.server.config.ConfigLoader { public <init>(); }
-keep interface io.ktor.serialization.kotlinx.KotlinxSerializationExtensionProvider { *; }
-keep class * implements io.ktor.serialization.kotlinx.KotlinxSerializationExtensionProvider { public <init>(); }
-keep interface org.slf4j.spi.SLF4JServiceProvider { *; }
-keep class * implements org.slf4j.spi.SLF4JServiceProvider { public <init>(); }

# 流式诊断以 simpleName 作为事件计数键，只固定名称，不保留无用成员。
-keepnames class com.yuzhiqiang.antigravity.proxy.model.NeutralStreamChunk$*

# SQLite 原生库路径由加载器的 package 动态拼接，必须保持 org/sqlite/native。
-keepnames class org.sqlite.SQLiteJDBCLoader

# OkHttp 的可选 Android/TLS provider 分支；桌面使用 JDK TLS，不引入这些实现。
-dontwarn android.os.Build**
-dontwarn android.security.NetworkSecurityPolicy
-dontwarn android.net.ssl.SSLSockets
-dontwarn android.net.http.X509TrustManagerExtensions
-dontwarn android.util.Log
-dontwarn org.bouncycastle.jsse.**
-dontwarn org.conscrypt.**
-dontwarn org.openjsse.**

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
