package com.yuzhiqiang.antigravity.domain.model

enum class AgentActionType {
    CHAT_RESPONSE,
    CODE_SEARCH,
    FILE_READ,
    CODE_EDIT,
    COMMAND_EXEC,
    WEB_SEARCH,
    SUBAGENT,
    CUSTOM_TOOL
}

object AgentActionClassifier {

    fun classify(toolCallName: String?): AgentActionType {
        if (toolCallName.isNullOrBlank()) return AgentActionType.CHAT_RESPONSE
        val clean = toolCallName.trim().lowercase()
        return when (clean) {
            "grep_search", "find_by_name", "list_dir" -> AgentActionType.CODE_SEARCH
            "view_file", "read_resource" -> AgentActionType.FILE_READ
            "replace_file_content", "write_to_file" -> AgentActionType.CODE_EDIT
            "run_command", "manage_task" -> AgentActionType.COMMAND_EXEC
            "search_web", "read_url_content" -> AgentActionType.WEB_SEARCH
            "invoke_subagent", "manage_subagents", "send_message", "define_subagent" -> AgentActionType.SUBAGENT
            else -> AgentActionType.CUSTOM_TOOL
        }
    }
}
