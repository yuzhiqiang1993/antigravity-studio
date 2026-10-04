"""Exercise the real Gradle architecture gate with batch fixtures for fast execution."""

import json
import pathlib
import subprocess
import tempfile
import unittest


ROOT = pathlib.Path(__file__).resolve().parents[1]


class ArchitectureRulesTest(unittest.TestCase):
    def run_gate(self, configuration="", source=None, package="domain.model",
                 dependency_configuration=None, dependency_target=":application",
                 unknown_module=False, module=":core:model", task="checkModuleArchitecture"):
        with tempfile.TemporaryDirectory(prefix="studio-architecture-") as directory:
            root = pathlib.Path(directory)
            if source is not None:
                folder = root / "src/main/kotlin/com/yuzhiqiang/antigravity" / package.replace(".", "/")
                folder.mkdir(parents=True, exist_ok=True)
                fixture = folder / "Fixture.kt"
                fixture.write_text(source, encoding="utf-8")
                configuration += f'\nsources.setFrom(new File("{fixture.as_posix()}"))\n'
            script = root / "fixture.init.gradle"
            settings = (
                'settingsEvaluated { settings ->\n'
                '  settings.include(":unmapped")\n'
                f'  settings.project(":unmapped").projectDir = new File("{root.as_posix()}")\n'
                '}\n'
            ) if unknown_module else ""
            dependency = (
                f'  rootProject.project("{module}").dependencies.add("{dependency_configuration}", '
                f'rootProject.project("{dependency_target}"))\n'
            ) if dependency_configuration else ""
            script.write_text(
                settings + 'gradle.projectsEvaluated {\n' + dependency +
                f'  rootProject.project("{module}").tasks.named("{task}") {{\n'
                + configuration + '\n  }\n}\n',
                encoding="utf-8",
            )
            return subprocess.run(
                [str(ROOT / "gradlew"), f"{module}:{task}", "--offline",
                 "--no-configuration-cache", "--console=plain", "-I", str(script)],
                cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=120,
            )

    def assert_rejected(self, result, diagnostics):
        self.assertNotEqual(0, result.returncode, f"Expected gate failure but succeeded:\n{result.stdout}")
        if isinstance(diagnostics, str):
            diagnostics = [diagnostics]
        for diagnostic in diagnostics:
            self.assertIn(diagnostic, result.stdout, f"Diagnostic '{diagnostic}' not found in:\n{result.stdout}")

    def test_ui_architecture_rejects_platform_and_domain_leaks(self):
        source = """package com.yuzhiqiang.antigravity.ui.presentation
import java.io.File
import java.nio.file.Files
import java.awt.Window
import javax.swing.JFileChooser
import java.lang.Runtime
import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.auth.GoogleAuthService
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import com.yuzhiqiang.antigravity.host.HostProcessOperations
import com.yuzhiqiang.antigravity.services.doctor.DoctorEngine
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager
import com.yuzhiqiang.antigravity.services.account.ClaudeScreeningService
import com.yuzhiqiang.antigravity.contracts.port.ExamplePort

val call0 = Runtime.getRuntime()
val call1 = System.getProperty("os.name")
val call2 = System.getenv("HOME")
val call3 = ProcessBuilder("ls")
val fqStore: com.yuzhiqiang.antigravity.data.storage.AccountStore? = null
val fqOps: com.yuzhiqiang.antigravity.host.HostProcessOperations? = null
"""
        result = self.run_gate(source=source, package="ui.presentation", module=":ui")
        expected_diagnostics = [
            "java.io", "java.nio", "java.awt", "javax.swing", "java.lang.Runtime",
            "com.yuzhiqiang.antigravity.core.file", "com.yuzhiqiang.antigravity.core.platform",
            "com.yuzhiqiang.antigravity.data.storage.AccountStore",
            "com.yuzhiqiang.antigravity.data.storage.ConfigStore",
            "com.yuzhiqiang.antigravity.data.auth.GoogleAuthService",
            "com.yuzhiqiang.antigravity.host.ide",
            "com.yuzhiqiang.antigravity.host.credentials",
            "com.yuzhiqiang.antigravity.host.HostProcessOperations",
            "com.yuzhiqiang.antigravity.services.doctor",
            "com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator",
            "com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager",
            "com.yuzhiqiang.antigravity.services.account",
            "com.yuzhiqiang.antigravity.contracts.port",
            "Runtime.getRuntime(", "System.getProperty(", "System.getenv(", "ProcessBuilder("
        ]
        self.assert_rejected(result, expected_diagnostics)

    def test_application_architecture_rejects_composition_and_concrete_stores(self):
        source = """package com.yuzhiqiang.antigravity.services
import java.io.File
import java.nio.file.Files
import java.awt.Window
import javax.swing.JFileChooser
import java.lang.Runtime
import org.koin.dsl.module
import io.ktor.server.engine.embeddedServer
import io.ktor.client.HttpClient
import com.sun.jna.Native
import java.sql.DriverManager
import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.data.storage.ConfigStore
import com.yuzhiqiang.antigravity.data.update.AppUpdateDownloader
import com.yuzhiqiang.antigravity.host.ide.IdeHostManager
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer

val call0 = Runtime.getRuntime()
val call1 = System.getProperty("os.name")
val call2 = System.getenv("HOME")
val call3 = ProcessBuilder("ls")
val fqStore: com.yuzhiqiang.antigravity.data.storage.AccountStore? = null
val fqProxy: com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer? = null
"""
        result = self.run_gate(source=source, package="services", module=":application")
        expected_diagnostics = [
            "java.io", "java.nio", "java.awt", "javax.swing", "java.lang.Runtime",
            "org.koin", "io.ktor.server", "io.ktor.client", "com.sun.jna", "java.sql",
            "com.yuzhiqiang.antigravity.core.file", "com.yuzhiqiang.antigravity.core.platform",
            "com.yuzhiqiang.antigravity.data.storage.AccountStore",
            "com.yuzhiqiang.antigravity.data.storage.ConfigStore",
            "com.yuzhiqiang.antigravity.data.update.AppUpdateDownloader",
            "com.yuzhiqiang.antigravity.host.ide.IdeHostManager",
            "com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer",
            "Runtime.getRuntime(", "System.getProperty(", "System.getenv(", "ProcessBuilder("
        ]
        self.assert_rejected(result, expected_diagnostics)

    def test_contracts_architecture_rejects_state_and_implementations(self):
        source = """package com.yuzhiqiang.antigravity.contracts.port
import io.ktor.client.HttpClient
import java.io.File
import org.koin.core.Koin
import com.yuzhiqiang.antigravity.i18n.I18nManager

class MutableRegistry
object Registry
interface ValidPort {
    companion object {
        var current: Int = 0
    }
}
val fqFile: java.io.File? = null
val fqClient: io.ktor.client.HttpClient? = null
"""
        result = self.run_gate(source=source, package="contracts.port", module=":core:contracts")
        expected_diagnostics = [
            "Contract cannot own mutable state or implementation",
            "io.ktor", "java.io", "org.koin", "com.yuzhiqiang.antigravity.i18n"
        ]
        self.assert_rejected(result, expected_diagnostics)

    def test_data_and_host_reject_cross_layer_leaks(self):
        data_source = """package com.yuzhiqiang.antigravity.data.storage
import com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.services.models.ModelIdentityRegistryHolder
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
val p = ProcessBuilder("ls")
"""
        result_data = self.run_gate(source=data_source, package="data.storage", module=":data")
        self.assert_rejected(result_data, [
            "com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore",
            "com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator",
            "com.yuzhiqiang.antigravity.services.models.ModelIdentityRegistryHolder",
            "com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer",
            "ProcessBuilder("
        ])

        host_source = """package com.yuzhiqiang.antigravity.host
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
val p = ProcessBuilder("ls")
"""
        result_host = self.run_gate(source=host_source, package="host", module=":host")
        self.assert_rejected(result_host, [
            "com.yuzhiqiang.antigravity.data.storage.AccountStore",
            "com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator",
            "com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer",
            "ProcessBuilder("
        ])

    def test_desktop_app_rejects_testing_frameworks_in_production(self):
        source = """package com.yuzhiqiang.antigravity.studio
import org.junit.Test
import org.testng.annotations.Test as TestNg
import kotlin.test.Test as KTest
import io.mockk.mockk
import com.yuzhiqiang.antigravity.data.storage.AccountStore
import com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer
"""
        result = self.run_gate(source=source, package="studio", module=":desktopApp")
        self.assert_rejected(result, [
            "org.junit.Test", "org.testng.annotations.Test", "kotlin.test.Test", "io.mockk.mockk"
        ])

    def test_package_structure_and_ownership_gates(self):
        # 1. 验证 package 与目录不一致被拦截
        result_mismatch = self.run_gate(
            source="package com.yuzhiqiang.antigravity.domain.service\nclass Fixture\n",
            package="domain.model", module=":core:model"
        )
        self.assert_rejected(result_mismatch, "does not match directory")

        # 2. 验证 package 超出本模块归属范围被拦截
        result_outside = self.run_gate(
            source="package com.yuzhiqiang.antigravity.core.platform\nclass Fixture\n",
            package="core.platform", module=":core:model"
        )
        self.assert_rejected(result_outside, "outside this module")

        # 3. 验证合法 domain package 正常放行
        result_valid = self.run_gate(
            source="package com.yuzhiqiang.antigravity.domain.model\nclass Fixture\n",
            package="domain.model", module=":core:model"
        )
        self.assertEqual(0, result_valid.returncode, result_valid.stdout)

    def test_project_dependency_boundaries(self):
        # 1. 拦截反向非法工程依赖
        result_reverse = self.run_gate(module=":host", dependency_configuration="implementation", dependency_target=":application")
        self.assert_rejected(result_reverse, "Forbidden project dependency: :application")

        # 2. 拦截未声明的新模块
        result_unknown = self.run_gate(unknown_module=True)
        self.assert_rejected(result_unknown, "Update architectureDependencies")

    def test_ci_covers_every_physical_module(self):
        workflow = (ROOT / ".github/workflows/ci.yml").read_text()
        for name in ("core", "application", "proxy", "host", "data", "ui", "desktopApp"):
            self.assertEqual(2, workflow.count(f"- '{name}/**'"), name)

    def test_main_source_paths_have_one_module_owner(self):
        owners = {}
        modules = [path for path in ROOT.iterdir() if path.is_dir()]
        modules += list((ROOT / "core").iterdir())
        for module in modules:
            source = module / "src/main/kotlin"
            for path in source.rglob("*.kt"):
                relative = path.relative_to(source).as_posix()
                self.assertNotIn(relative, owners, f"Duplicate main source: {relative}: {owners.get(relative)} and {module}")
                owners[relative] = module

    def test_main_packages_have_exclusive_module_ownership(self):
        import re
        base_prefix = "com.yuzhiqiang.antigravity."
        pkg_pattern = re.compile(r'^\s*package\s+([\w.]+)')
        pkg_owners = {}
        top_prefix_owners = {}
        modules = [path for path in ROOT.iterdir() if path.is_dir()]
        modules += list((ROOT / "core").iterdir())
        for module in modules:
            for source_set in ("src/main/kotlin", "src/test/kotlin", "src/testFixtures/kotlin"):
                source = module / source_set
                if not source.exists():
                    continue
                for path in source.rglob("*.kt"):
                    expected_pkg = ".".join(path.relative_to(source).parts[:-1])
                    with open(path, "r", encoding="utf-8") as f:
                        for line in f:
                            match = pkg_pattern.match(line)
                            if match:
                                pkg = match.group(1)
                                self.assertEqual(expected_pkg, pkg, f"Package-directory mismatch in {path}: {pkg} != {expected_pkg}")
                                if pkg in pkg_owners and pkg_owners[pkg] != module.name:
                                    self.fail(f"Split package detected: {pkg} is declared in both {pkg_owners[pkg]} and {module.name} ({path.name})")
                                pkg_owners[pkg] = module.name
                                if pkg.startswith(base_prefix):
                                    top_seg = pkg[len(base_prefix):].split(".", 1)[0]
                                    if top_seg in top_prefix_owners and top_prefix_owners[top_seg] != module.name:
                                        self.fail(f"Namespace prefix overlap: {base_prefix}{top_seg}.* is shared by {top_prefix_owners[top_seg]} and {module.name} ({path.name})")
                                    top_prefix_owners[top_seg] = module.name
                                break


class ResolvedClasspathTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with tempfile.TemporaryDirectory(prefix="studio-classpath-") as directory:
            script = pathlib.Path(directory) / "classpath.init.gradle"
            script.write_text('''
gradle.projectsEvaluated {
    def targets = [
        ":core:model": ["runtimeClasspath"],
        ":core:contracts": ["runtimeClasspath"],
        ":core:network": ["runtimeClasspath"],
        ":data": ["runtimeClasspath"],
        ":host": ["runtimeClasspath"],
        ":application": ["runtimeClasspath", "testRuntimeClasspath"],
        ":ui": ["compileClasspath", "testCompileClasspath"],
        ":desktopApp": ["runtimeClasspath"]
    ]
    targets.each { path, names ->
        def owner = rootProject.project(path)
        owner.tasks.register("architectureClasspathSnapshot") {
            doLast {
                def snapshot = [:]
                names.each { name ->
                    def configuration = owner.configurations.getByName(name)
                    def resolution = configuration.incoming.resolutionResult
                    resolution.allDependencies.each { dependency ->
                        if (dependency instanceof org.gradle.api.artifacts.result.UnresolvedDependencyResult) {
                            throw new GradleException("Unresolved dependency in ${path}:${name}", dependency.failure)
                        }
                    }
                    snapshot[path + ":" + name] = resolution.allComponents.collect { component ->
                        def id = component.id
                        id instanceof org.gradle.api.artifacts.component.ProjectComponentIdentifier
                            ? "project " + id.projectPath : id.displayName
                    }.sort()
                }
                println("ARCHITECTURE_CLASSPATH=" + groovy.json.JsonOutput.toJson(snapshot))
            }
        }
    }
}
''', encoding="utf-8")
            result = subprocess.run(
                [str(ROOT / "gradlew"), "architectureClasspathSnapshot", "--offline",
                 "--no-configuration-cache", "--console=plain", "-I", str(script)],
                cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=120,
            )
            if result.returncode != 0:
                raise AssertionError(result.stdout)
            prefix = "ARCHITECTURE_CLASSPATH="
            cls.classpaths = {}
            for line in result.stdout.splitlines():
                if line.startswith(prefix):
                    cls.classpaths.update(json.loads(line[len(prefix):]))

    def test_model_only_has_value_and_serialization_libraries(self):
        components = self.classpaths[":core:model:runtimeClasspath"]
        self.assertIn("project :core:model", components)
        allowed = ("project :core:model", "org.jetbrains.kotlin:kotlin-stdlib:",
                   "org.jetbrains:annotations:", "org.jetbrains.kotlinx:kotlinx-serialization-")
        self.assertEqual([], [item for item in components if not item.startswith(allowed)])

    def test_ui_cannot_compile_against_database_implementation(self):
        components = self.classpaths[":ui:compileClasspath"]
        self.assertNotIn("project :application", components)
        self.assertEqual([], [item for item in components if item.startswith(
            ("project :data", "androidx.room:", "androidx.sqlite:"))])

    def test_ui_tests_cannot_compile_against_data_implementation(self):
        components = self.classpaths[":ui:testCompileClasspath"]
        self.assertNotIn("project :data", components)
        self.assertFalse(any(item.startswith(("androidx.room:", "androidx.sqlite:")) for item in components))

    def test_ui_cannot_compile_against_host_implementation(self):
        for configuration in ("compileClasspath", "testCompileClasspath"):
            self.assertNotIn("project :host", self.classpaths[f":ui:{configuration}"])

    def test_host_only_depends_on_foundations(self):
        components = self.classpaths[":host:runtimeClasspath"]
        projects = [item for item in components if item.startswith("project ")]
        self.assertEqual(["project :core:contracts", "project :core:model", "project :core:runtime", "project :host"], projects)
        self.assertFalse(any(item.startswith(("androidx.room:", "io.ktor:ktor-server-", "org.jetbrains.compose."))
                             for item in components))

    def test_contracts_only_expose_model_and_coroutine_libraries(self):
        components = self.classpaths[":core:contracts:runtimeClasspath"]
        self.assertIn("project :core:model", components)
        self.assertTrue(any(item.startswith("org.jetbrains.kotlinx:kotlinx-coroutines-core") for item in components))
        allowed = ("project :core:contracts", "project :core:model", "org.jetbrains.kotlin:kotlin-stdlib:",
                   "org.jetbrains:annotations:", "org.jetbrains.kotlinx:kotlinx-serialization-",
                   "org.jetbrains.kotlinx:kotlinx-coroutines-")
        self.assertEqual([], [item for item in components if not item.startswith(allowed)])

    def test_ui_cannot_compile_against_network_module(self):
        self.assertNotIn("project :core:network", self.classpaths[":ui:compileClasspath"])

    def test_network_has_no_business_or_server_dependencies(self):
        components = self.classpaths[":core:network:runtimeClasspath"]
        projects = sorted([item for item in components if item.startswith("project ")])
        self.assertEqual(["project :core:model", "project :core:network", "project :core:runtime"], projects)
        forbidden = ("androidx.room:", "io.ktor:ktor-server-", "io.insert-koin:", "androidx.compose.")
        self.assertEqual([], [item for item in components if item.startswith(forbidden)])

    def test_data_only_depends_on_foundations(self):
        components = self.classpaths[":data:runtimeClasspath"]
        projects = [item for item in components if item.startswith("project ")]
        self.assertEqual(["project :core:contracts", "project :core:model", "project :core:network", "project :core:runtime", "project :data"], projects)
        self.assertFalse(any(item.startswith(("project :proxy", "project :host", "project :application", "androidx.compose."))
                             for item in components))

    def test_data_has_a_runtime_http_engine(self):
        self.assertTrue(any(item.startswith("io.ktor:ktor-client-okhttp-jvm:")
                            for item in self.classpaths[":data:runtimeClasspath"]))

    def test_application_production_does_not_pull_ui_or_test_only_clients(self):
        components = self.classpaths[":application:runtimeClasspath"]
        projects = sorted([item for item in components if item.startswith("project ")])
        self.assertEqual(["project :application", "project :core:contracts", "project :core:i18n", "project :core:model", "project :core:runtime"], projects)
        forbidden = ("project :ui", "project :desktopApp", "org.jetbrains.compose.", "androidx.compose.",
                     "project :host", "project :proxy", "project :data", "project :core:network",
                     "io.ktor:ktor-client", "io.ktor:ktor-client-cio", "io.ktor:ktor-client-logging",
                     "io.ktor:ktor-server-cors", "io.ktor:ktor-server-content-negotiation")
        self.assertEqual([], [item for item in components if item.startswith(forbidden)])

    def test_desktop_retains_runtime_logging_backend(self):
        self.assertTrue(any(item.startswith("org.slf4j:slf4j-nop:")
                            for item in self.classpaths[":desktopApp:runtimeClasspath"]))


class UnusedRulesTest(unittest.TestCase):
    def test_unused_gate_rejects_dirty_fixture_and_accepts_clean(self):
        with tempfile.TemporaryDirectory(prefix="unused-rules-") as tmp:
            fixture = pathlib.Path(tmp) / "fixture"
            fixture.mkdir()
            # 1. 未使用资源
            res = fixture / "ui/src/main/composeResources/drawable/unused.svg"
            res.parent.mkdir(parents=True, exist_ok=True)
            res.write_text("<svg/>", encoding="utf-8")
            # 2. 临时垃圾文件
            junk = fixture / ".DS_Store"
            junk.write_text("junk", encoding="utf-8")
            # 3. 废弃文件死灰复燃
            orphan = fixture / "ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/components/CompactDualQuotaBar.kt"
            orphan.parent.mkdir(parents=True, exist_ok=True)
            orphan.write_text("", encoding="utf-8")
            # 4. 死代码/废弃函数
            dead = fixture / "data/src/main/kotlin/com/yuzhiqiang/antigravity/data/network/AccountHttpClientRegistry.kt"
            dead.parent.mkdir(parents=True, exist_ok=True)
            dead.write_text("fun invalidate() {}", encoding="utf-8")

            script = pathlib.Path(tmp) / "unused.init.gradle"
            script.write_text("gradle.projectsEvaluated { rootProject.tasks.named('checkUnused') { "
                              f"rootDirProp.set(new File({json.dumps(str(fixture))})) }} }}\n", encoding="utf-8")
            result = subprocess.run(
                [str(ROOT / "gradlew"), "checkUnused", "--offline", "--no-configuration-cache",
                 "--console=plain", "-I", str(script)],
                cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=120,
            )
            self.assertNotEqual(0, result.returncode)
            for diag in ("未使用的 Compose 资源", "临时垃圾文件", "废弃文件死灰复燃", "死代码/废弃函数"):
                self.assertIn(diag, result.stdout)


if __name__ == "__main__":
    unittest.main()
