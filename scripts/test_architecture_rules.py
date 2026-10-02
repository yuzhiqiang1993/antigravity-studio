"""Exercise the real Gradle architecture gate without editing project sources."""

import json
import pathlib
import subprocess
import tempfile
import unittest


ROOT = pathlib.Path(__file__).resolve().parents[1]


class ArchitectureRulesTest(unittest.TestCase):
    def test_ui_and_application_reject_platform_implementations(self):
        references = {
            "java.io.File": "java.io", "java.nio.file.Files": "java.nio",
            "java.awt.Window": "java.awt", "javax.swing.JFileChooser": "javax.swing",
            "java.lang.Runtime": "java.lang.Runtime",
            "com.yuzhiqiang.antigravity.core.file.AtomicFileWriter": "com.yuzhiqiang.antigravity.core.file",
            "com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService": "com.yuzhiqiang.antigravity.core.platform",
        }
        calls = ("Runtime.getRuntime()", 'System.getProperty("os.name")', 'System.getenv("HOME")')
        for module, package in ((":ui", "ui"), (":application", "services")):
            for qualified in (False, True):
                with self.subTest(module=module, qualified=qualified):
                    source = f"package com.yuzhiqiang.antigravity.{package}\n"
                    source += "\n".join(
                        f"val ref{index} = {reference}::class" if qualified else f"import {reference}"
                        for index, reference in enumerate(references)
                    )
                    source += "\n" + "\n".join(f"val call{index} = {call}" for index, call in enumerate(calls))
                    result = self.run_gate("", source, package=package, module=module)
                    for diagnostic in references.values():
                        self.assert_rejected(result, diagnostic)
                    for call in calls:
                        self.assert_rejected(result, call.split("(")[0] + "(")

    def test_application_cannot_reintroduce_composition_or_concrete_stores(self):
        for imported in ("org.koin.dsl.module", "io.ktor.server.engine.embeddedServer",
                         "io.ktor.client.HttpClient",
                         "com.sun.jna.Native", "java.sql.DriverManager",
                         "com.yuzhiqiang.antigravity.data.storage.AccountStore",
                         "com.yuzhiqiang.antigravity.data.storage.ConfigStore",
                         "com.yuzhiqiang.antigravity.host.ide.IdeHostManager",
                         "com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.services\nimport " + imported,
                                       package="services", module=":application")
                self.assert_rejected(result, imported)

    def test_application_cannot_import_update_engine(self):
        imported = "com.yuzhiqiang.antigravity.data.update.AppUpdateDownloader"
        result = self.run_gate("", f"package com.yuzhiqiang.antigravity.services\nimport {imported}\n",
                               package="services", module=":application")
        self.assert_rejected(result, imported)

    def test_update_service_package_cannot_import_io_or_network_or_update_engine(self):
        for imported in ("java.io.File", "java.nio.file.Path", "java.net.URI",
                         "io.ktor.client.HttpClient", "okhttp3.OkHttpClient",
                         "com.yuzhiqiang.antigravity.data.update.UpdateChecker"):
            with self.subTest(imported=imported):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.services.update\nimport {imported}\n",
                                       package="services.update", module=":application",
                                       task="checkUpdateServiceArchitecture")
                self.assert_rejected(result, imported)

    def test_account_switch_package_cannot_import_or_reference_concrete_host_managers(self):
        for pkg, name in (("com.yuzhiqiang.antigravity.host.ide", "IdeHostManager"),
                          ("com.yuzhiqiang.antigravity.host.app", "AppHostManager"),
                          ("com.yuzhiqiang.antigravity.host.extension", "ExtensionHostManager"),
                          ("com.yuzhiqiang.antigravity.host.credentials", "OfficialCredentialsStore")):
            ref = f"{pkg}.{name}"
            with self.subTest(imported=ref):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.services.auth\nimport {ref}\n",
                                       package="services.auth", module=":application",
                                       task="checkAccountSwitchArchitecture")
                self.assert_rejected(result, pkg)
            with self.subTest(fully_qualified=ref):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.services.auth\nval x = {ref}.toString()\n",
                                       package="services.auth", module=":application",
                                       task="checkAccountSwitchArchitecture")
                self.assert_rejected(result, pkg)

    def test_contracts_reject_stateful_implementations(self):
        for declaration in ("class MutableRegistry", "object Registry", "interface Registry { companion object { var current: Int = 0 } }"):
            with self.subTest(declaration=declaration):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.contracts.port\n" + declaration,
                                       package="contracts.port", module=":core:contracts")
                self.assert_rejected(result, "Contract cannot own mutable state or implementation")

    def test_ci_covers_every_physical_module(self):
        workflow = (ROOT / ".github/workflows/ci.yml").read_text()
        for name in ("core", "application", "proxy", "host", "data", "ui", "desktopApp"):
            self.assertEqual(2, workflow.count(f"- '{name}/**'"), name)

    def run_gate(self, configuration, source=None, package="domain.model", dependency_configuration=None,
                 dependency_target=":application", unknown_module=False,
                 module=":core:model", task="checkModuleArchitecture"):
        with tempfile.TemporaryDirectory(prefix="studio-architecture-") as directory:
            root = pathlib.Path(directory)
            if source is not None:
                folder = root / "src/main/kotlin/com/yuzhiqiang/antigravity" / package.replace(".", "/")
                folder.mkdir(parents=True)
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

    def assert_rejected(self, result, diagnostic):
        self.assertNotEqual(0, result.returncode, result.stdout)
        self.assertIn(diagnostic, result.stdout)

    def test_model_and_data_cannot_import_global_identity_runtime(self):
        imported = "com.yuzhiqiang.antigravity.services.models.ModelIdentityRegistryHolder"
        for module, package in ((":core:model", "domain.service"), (":data", "data.storage")):
            with self.subTest(module=module):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.{package}\n"
                                       f"import {imported}\n", package=package, module=module)
                self.assert_rejected(result, imported)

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

    def test_host_cannot_depend_on_application(self):
        for configuration in ("implementation", "testImplementation", "runtimeOnly"):
            with self.subTest(configuration=configuration):
                result = self.run_gate("", module=":host", dependency_configuration=configuration)
                self.assert_rejected(result, "Forbidden project dependency: :application")

    def test_host_cannot_import_application_or_persistence(self):
        for imported in ("com.yuzhiqiang.antigravity.data.storage.AccountStore",
                         "com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator",
                         "com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.host\n"
                                       f"import {imported}\n", package="host", module=":host")
                self.assert_rejected(result, imported)

    def test_data_cannot_depend_on_application(self):
        for configuration in ("implementation", "testImplementation", "runtimeOnly"):
            with self.subTest(configuration=configuration):
                result = self.run_gate("", module=":data", dependency_configuration=configuration)
                self.assert_rejected(result, "Forbidden project dependency: :application")

    def test_data_cannot_import_orchestration_or_proxy_runtime(self):
        for imported in ("com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore",
                         "com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator",
                         "com.yuzhiqiang.antigravity.host.app.AppHostManager",
                         "com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder",
                         "com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.data.storage\n"
                                       f"import {imported}\n", package="data.storage", module=":data")
                self.assert_rejected(result, imported)

    def test_network_cannot_depend_on_application(self):
        for configuration in ("implementation", "testImplementation"):
            with self.subTest(configuration=configuration):
                result = self.run_gate("", module=":core:network", dependency_configuration=configuration)
                self.assert_rejected(result, "Forbidden project dependency: :application")

    def test_network_cannot_import_business_implementations(self):
        for imported in ("com.yuzhiqiang.antigravity.data.storage.AccountStore",
                         "com.yuzhiqiang.antigravity.domain.model.account.AccountInfo",
                         "com.yuzhiqiang.antigravity.data.auth.GoogleAuthService",
                         "io.ktor.server.application.Application"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.network\n"
                                       f"import {imported}\n", package="network", module=":core:network")
                self.assert_rejected(result, imported)

    def test_valid_domain_package(self):
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.domain.model\nclass Fixture\n")
        self.assertEqual(0, result.returncode, result.stdout)

    def test_reverse_project_dependency(self):
        result = self.run_gate("", dependency_configuration="implementation")
        self.assert_rejected(result, "Forbidden project dependency: :application")

    def test_test_dependency_cannot_bypass_layering(self):
        result = self.run_gate("", dependency_configuration="testImplementation")
        self.assert_rejected(result, "Forbidden project dependency: :application")

    def test_application_cannot_depend_on_implementation_modules(self):
        for mod in (":host", ":proxy", ":data", ":core:network"):
            with self.subTest(module=mod):
                result = self.run_gate("", package="services", module=":application",
                                       dependency_configuration="implementation", dependency_target=mod)
                self.assert_rejected(result, f"Forbidden project dependency: {mod}")

    def test_new_module_requires_an_explicit_boundary(self):
        result = self.run_gate("", unknown_module=True)
        self.assert_rejected(result, "Update architectureDependencies")

    def test_forbidden_runtime_import(self):
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.domain.model\nimport java.awt.Desktop\n")
        self.assert_rejected(result, "java.awt.Desktop")

    def test_wrong_module_ownership(self):
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.core.platform\nclass Fixture\n", "core.platform")
        self.assert_rejected(result, "outside this module")

    def test_package_directory_mismatch(self):
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.domain.service\nclass Fixture\n")
        self.assert_rejected(result, "does not match directory")

    def test_ui_cannot_import_managed_activity_repository(self):
        for name in ("ManagedActivityRepository", "DefaultActivityRepository"):
            with self.subTest(name=name):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.domain.model\n"
                                       f"import com.yuzhiqiang.antigravity.data.activity.{name}\n", module=":ui")
                self.assert_rejected(result, f"com.yuzhiqiang.antigravity.data.activity.{name}")

    def test_contracts_cannot_depend_on_application_even_in_tests(self):
        for configuration in ("implementation", "testImplementation", "runtimeOnly"):
            with self.subTest(configuration=configuration):
                result = self.run_gate("", dependency_configuration=configuration, module=":core:contracts")
                self.assert_rejected(result, "Forbidden project dependency: :application")

    def test_contracts_cannot_import_technical_or_global_state_types(self):
        for imported in ("io.ktor.client.HttpClient", "java.io.File",
                         "com.yuzhiqiang.antigravity.i18n.I18nManager", "org.koin.core.Koin"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.contracts.app.activity\n"
                                       f"import {imported}\n", package="contracts.app.activity", module=":core:contracts")
                self.assert_rejected(result, imported)

    def test_ui_cannot_consume_implementation_ports(self):
        imported = "com.yuzhiqiang.antigravity.contracts.port.ExamplePort"
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                               f"import {imported}\n", package="ui.presentation", module=":ui")
        self.assert_rejected(result, imported)

    def test_ui_presentation_cannot_import_composition_root_di(self):
        imported = "com.yuzhiqiang.antigravity.studio.di.ApplicationModule"
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                               f"import {imported}\n", package="ui.presentation", module=":ui",
                               task="checkActivityPresentationArchitecture")
        self.assert_rejected(result, imported)

    def test_ui_cannot_import_account_screening_implementation(self):
        imported = "com.yuzhiqiang.antigravity.services.account.ClaudeScreeningService"
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                               f"import {imported}\n", package="ui.presentation", module=":ui")
        self.assert_rejected(result, imported)

    def test_ui_cannot_import_switch_coordinator(self):
        imported = "com.yuzhiqiang.antigravity.services.auth.HotSwitchCoordinator"
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                               f"import {imported}\n", package="ui.presentation", module=":ui")
        self.assert_rejected(result, imported)

    def test_ui_cannot_import_token_renewal_implementation(self):
        imported = "com.yuzhiqiang.antigravity.services.auth.TokenRenewalManager"
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                               f"import {imported}\n", package="ui.presentation", module=":ui")
        self.assert_rejected(result, imported)

    def test_ui_cannot_import_authentication_implementations(self):
        for imported in ("com.yuzhiqiang.antigravity.data.auth.GoogleAuthService",
                         "com.yuzhiqiang.antigravity.services.auth.DefaultAccountAuthenticationService"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                                       f"import {imported}\n", package="ui.presentation", module=":ui")
                self.assert_rejected(result, imported)

    def test_ui_cannot_import_config_storage_implementation(self):
        imported = "com.yuzhiqiang.antigravity.data.storage.ConfigStore"
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                               f"import {imported}\n", package="ui.presentation", module=":ui")
        self.assert_rejected(result, imported)

    def test_ui_cannot_import_external_credentials_adapter(self):
        imported = "com.yuzhiqiang.antigravity.host.credentials.OfficialCredentialsStore"
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                               f"import {imported}\n", package="ui.presentation", module=":ui")
        self.assert_rejected(result, imported)

    def test_ui_cannot_import_account_storage_implementation(self):
        imported = "com.yuzhiqiang.antigravity.data.storage.AccountStore"
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                               f"import {imported}\n", package="ui.presentation", module=":ui")
        self.assert_rejected(result, imported)

    def test_ui_cannot_own_host_observers(self):
        for name in ("host.events.HostFileWatcher", "host.events.HostEventHub",
                     "services.host.HostObservationRuntime"):
            imported = f"com.yuzhiqiang.antigravity.{name}"
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                                       f"import {imported}\n", package="ui.presentation", module=":ui")
                self.assert_rejected(result, imported)

    def test_ui_cannot_manage_host_account_synchronization(self):
        for imported in ("com.yuzhiqiang.antigravity.host.credentials.HostAccountDetector",
                         "com.yuzhiqiang.antigravity.services.auth.HostActiveStateHolder",
                         "com.yuzhiqiang.antigravity.services.auth.DefaultHostAccountService"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                                       f"import {imported}\n", package="ui.presentation", module=":ui")
                self.assert_rejected(result, imported)

    def test_activity_presentation_cannot_regress_to_engine_imports(self):
        for imported in ("com.yuzhiqiang.antigravity.data.storage.ConfigStore",
                         "com.yuzhiqiang.antigravity.proxy.activity.ActivityRecorder",
                         "com.yuzhiqiang.antigravity.services.activity.DefaultActivityService"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                                       f"import {imported}\n", package="ui.presentation", module=":ui",
                                       task="checkActivityPresentationArchitecture")
                self.assert_rejected(result, imported)


    def test_session_presentation_cannot_import_engine_implementations(self):
        for imported in ("com.yuzhiqiang.antigravity.services.session.SessionRefreshRuntime",
                         "com.yuzhiqiang.antigravity.host.session.source.SessionTitleGenerator",
                         "com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl",
                         "com.yuzhiqiang.antigravity.data.storage.AccountStore",
                         "com.yuzhiqiang.antigravity.proxy.catalog.OfficialCatalogProbe",
                         "com.yuzhiqiang.antigravity.studio.AppRuntime"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.session.presentation\n"
                                       f"import {imported}\n", package="ui.session.presentation", module=":ui",
                                       task="checkSessionPresentationArchitecture")
                self.assert_rejected(result, imported)

    def test_settings_presentation_cannot_import_engine_implementations(self):
        for imported in ("com.yuzhiqiang.antigravity.data.storage.ConfigStore",
                         "com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer",
                         "com.yuzhiqiang.antigravity.proxy.network.ConnectionTester",
                         "com.yuzhiqiang.antigravity.network.PlatformNetworkConfig",
                         "com.yuzhiqiang.antigravity.services.settings.DefaultSettingsService"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                                       f"import {imported}\n", package="ui.presentation", module=":ui",
                                       task="checkSettingsPresentationArchitecture")
                self.assert_rejected(result, imported)

    def test_update_presentation_cannot_import_io_or_engine(self):
        for imported in ("java.io.File",
                         "com.yuzhiqiang.antigravity.data.storage.ConfigStore",
                         "com.yuzhiqiang.antigravity.data.update.AppUpdateDownloader",
                         "com.yuzhiqiang.antigravity.data.update.UpdateChecker",
                         "com.yuzhiqiang.antigravity.studio.AppRuntime"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                                       f"import {imported}\n", package="ui.presentation", module=":ui",
                                       task="checkUpdatePresentationArchitecture")
                self.assert_rejected(result, imported)

    def test_model_cannot_leak_file_handles(self):
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.domain.model.update\n"
                               "import java.io.File\n", package="domain.model.update", module=":core:model")
        self.assert_rejected(result, "java.io.File")

    def test_model_cannot_use_fully_qualified_forbidden_types(self):
        for pkg, name in (("java.io", "File"), ("java.nio", "file.Path"), ("io.ktor", "client.HttpClient"),
                          ("com.yuzhiqiang.antigravity.services.models.ModelIdentityRegistryHolder", "")):
            ref = f"{pkg}.{name}".rstrip(".")
            with self.subTest(fully_qualified=ref):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.domain.model\nval x: {ref}? = null\n",
                                       package="domain.model", module=":core:model")
                self.assert_rejected(result, pkg)

    def test_contracts_cannot_use_fully_qualified_forbidden_types(self):
        for pkg, name in (("java.io", "File"), ("io.ktor", "client.HttpClient"),
                          ("com.yuzhiqiang.antigravity.i18n", "I18nManager")):
            ref = f"{pkg}.{name}".rstrip(".")
            with self.subTest(fully_qualified=ref):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.contracts.app.activity\nval x: {ref}? = null\n",
                                       package="contracts.app.activity", module=":core:contracts")
                self.assert_rejected(result, pkg)

    def test_application_cannot_use_fully_qualified_forbidden_types(self):
        for pkg, name in (("com.yuzhiqiang.antigravity.data", "storage.AccountStore"),
                          ("com.yuzhiqiang.antigravity.proxy", "server.LocalProxyServer"),
                          ("com.yuzhiqiang.antigravity.host.HostProcessOperations", "")):
            ref = f"{pkg}.{name}".rstrip(".")
            with self.subTest(fully_qualified=ref):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.services\nval x: {ref}? = null\n",
                                       package="services", module=":application")
                self.assert_rejected(result, pkg)

    def test_ui_cannot_use_fully_qualified_forbidden_types(self):
        for pkg, name in (("com.yuzhiqiang.antigravity.data.storage.AccountStore", ""),
                          ("com.yuzhiqiang.antigravity.host.HostProcessOperations", ""),
                          ("com.yuzhiqiang.antigravity.services.doctor", "DoctorEngine")):
            ref = f"{pkg}.{name}".rstrip(".")
            with self.subTest(fully_qualified=ref):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.ui.presentation\nval x: {ref}? = null\n",
                                       package="ui.presentation", module=":ui")
                self.assert_rejected(result, pkg)

    def test_host_presentation_cannot_import_implementations(self):
        for imported in ("com.yuzhiqiang.antigravity.services.host.DefaultHostService",
                         "com.yuzhiqiang.antigravity.studio.AppRuntime",
                         "com.yuzhiqiang.antigravity.data.storage.ConfigStore",
                         "com.yuzhiqiang.antigravity.host.HostProcessOperations",
                         "com.yuzhiqiang.antigravity.host.app.AppHostManager",
                         "com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                                       f"import {imported}\n", package="ui.presentation", module=":ui",
                                       task="checkHostPresentationArchitecture")
                self.assert_rejected(result, imported)

    def test_doctor_presentation_cannot_import_engine_or_host(self):
        for imported in ("com.yuzhiqiang.antigravity.services.doctor.DoctorEngine",
                         "com.yuzhiqiang.antigravity.host.app.AppHostManager",
                         "com.yuzhiqiang.antigravity.proxy.network.ConnectionTester",
                         "com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                                       f"import {imported}\n", package="ui.presentation", module=":ui",
                                       task="checkDoctorPresentationArchitecture")
                self.assert_rejected(result, imported)

    def test_model_presentation_cannot_own_storage_or_transport(self):
        for imported in ("com.yuzhiqiang.antigravity.data.storage.ConfigStore",
                         "com.yuzhiqiang.antigravity.services.models.DefaultModelService",
                         "com.yuzhiqiang.antigravity.proxy.adapters.AdapterFactory",
                         "com.yuzhiqiang.antigravity.proxy.network.ConnectionTester",
                         "com.yuzhiqiang.antigravity.domain.service.ProviderModelSynchronizer",
                         "com.yuzhiqiang.antigravity.studio.AppRuntime"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.dialogs.provider\n"
                                       f"import {imported}\n", package="ui.dialogs.provider", module=":ui",
                                       task="checkModelPresentationArchitecture")
                self.assert_rejected(result, imported)

    def test_usage_presentation_cannot_own_storage_or_runtime(self):
        for imported in ("com.yuzhiqiang.antigravity.data.usage.UsageRepository",
                         "com.yuzhiqiang.antigravity.data.storage.ConfigStore",
                         "com.yuzhiqiang.antigravity.services.usage.UsageRuntime",
                         "com.yuzhiqiang.antigravity.studio.AppRuntime"):
            with self.subTest(imported=imported):
                result = self.run_gate("", "package com.yuzhiqiang.antigravity.ui.presentation\n"
                                       f"import {imported}\n", package="ui.presentation", module=":ui",
                                       task="checkUsagePresentationArchitecture")
                self.assert_rejected(result, imported)

    def test_desktop_app_cannot_import_testing_frameworks_in_production(self):
        for imported in ("org.junit.Test", "org.testng.annotations.Test", "kotlin.test.Test", "io.mockk.mockk"):
            with self.subTest(imported=imported):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.studio\nimport {imported}\n",
                                       package="studio", module=":desktopApp")
                self.assert_rejected(result, imported)

    def test_tray_cannot_import_data_or_proxy(self):
        for imported in ("com.yuzhiqiang.antigravity.data.storage.ConfigStore",
                         "com.yuzhiqiang.antigravity.proxy.server.LocalProxyServer",
                         "com.yuzhiqiang.antigravity.host.ide.IdeHostManager"):
            with self.subTest(imported=imported):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.studio.tray\nimport {imported}\n",
                                       package="studio.tray", module=":desktopApp", task="checkTrayArchitecture")
                self.assert_rejected(result, imported)

    def test_desktop_shell_cannot_import_business_services_or_concrete_stores(self):
        for imported in ("com.yuzhiqiang.antigravity.data.storage.AccountStore",
                         "com.yuzhiqiang.antigravity.data.storage.ConfigStore",
                         "com.yuzhiqiang.antigravity.proxy.pool.AccountPoolManager",
                         "com.yuzhiqiang.antigravity.host.ide.IdeHostManager",
                         "com.yuzhiqiang.antigravity.services.update.DefaultUpdateService"):
            with self.subTest(imported=imported):
                result = self.run_gate("", f"package com.yuzhiqiang.antigravity.studio\nimport {imported}\n",
                                       package="studio", module=":desktopApp", task="checkDesktopShellArchitecture")
                self.assert_rejected(result, imported)

    def test_non_runtime_modules_cannot_use_bare_process_builder(self):
        result = self.run_gate("", "package com.yuzhiqiang.antigravity.host.process\n"
                               "val p = ProcessBuilder(\"ls\").start()\n",
                               package="host.process", module=":host")
        self.assert_rejected(result, "ProcessBuilder(")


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
    def test_unused_gate_rejects_each_rule_and_accepts_clean_sources(self):
        cases = (
            (None, "", None),
            ("ui/src/main/composeResources/drawable/unused.svg", "<svg/>", "未使用的 Compose 资源"),
            (".DS_Store", "fixture", "临时垃圾文件"),
            ("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/components/CompactDualQuotaBar.kt", "", "废弃文件死灰复燃"),
            ("data/src/main/kotlin/com/yuzhiqiang/antigravity/data/network/AccountHttpClientRegistry.kt", "fun invalidate() {}", "死代码/废弃函数"),
        )
        for path, content, diagnostic in cases:
            with self.subTest(path=path), tempfile.TemporaryDirectory(prefix="unused-rules-") as tmp:
                fixture = pathlib.Path(tmp) / "fixture"
                fixture.mkdir()
                if path:
                    target = fixture / path
                    target.parent.mkdir(parents=True, exist_ok=True)
                    target.write_text(content, encoding="utf-8")
                script = pathlib.Path(tmp) / "unused.init.gradle"
                script.write_text("gradle.projectsEvaluated { rootProject.tasks.named('checkUnused') { "
                                  f"rootDirProp.set(new File({json.dumps(str(fixture))})) }} }}\n", encoding="utf-8")
                result = subprocess.run(
                    [str(ROOT / "gradlew"), "checkUnused", "--offline", "--no-configuration-cache",
                     "--console=plain", "-I", str(script)],
                    cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, timeout=120,
                )
                if diagnostic:
                    self.assertIn(diagnostic, result.stdout)
                    self.assertNotEqual(0, result.returncode, result.stdout)
                else:
                    self.assertEqual(0, result.returncode, result.stdout)


if __name__ == "__main__":
    unittest.main()
