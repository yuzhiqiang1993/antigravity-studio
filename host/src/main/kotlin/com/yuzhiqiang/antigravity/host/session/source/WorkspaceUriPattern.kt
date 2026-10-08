package com.yuzhiqiang.antigravity.host.session.source

internal val WORKSPACE_URI_REGEX = Regex("""(?:file|vscode-remote|ssh)://[^\x00-\x1F\x7F]+""")
