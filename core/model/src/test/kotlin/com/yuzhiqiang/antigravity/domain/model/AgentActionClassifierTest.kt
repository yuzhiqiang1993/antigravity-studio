package com.yuzhiqiang.antigravity.domain.model

import kotlin.test.Test
import kotlin.test.assertEquals

class AgentActionClassifierTest {

    @Test
    fun classifiesNullOrBlankAsChatResponse() {
        assertEquals(AgentActionType.CHAT_RESPONSE, AgentActionClassifier.classify(null))
        assertEquals(AgentActionType.CHAT_RESPONSE, AgentActionClassifier.classify(""))
        assertEquals(AgentActionType.CHAT_RESPONSE, AgentActionClassifier.classify("   "))
    }

    @Test
    fun classifiesCodeSearchTools() {
        assertEquals(AgentActionType.CODE_SEARCH, AgentActionClassifier.classify("grep_search"))
        assertEquals(AgentActionType.CODE_SEARCH, AgentActionClassifier.classify("find_by_name"))
        assertEquals(AgentActionType.CODE_SEARCH, AgentActionClassifier.classify("list_dir"))
        assertEquals(AgentActionType.CODE_SEARCH, AgentActionClassifier.classify("  Grep_Search  "))
    }

    @Test
    fun classifiesFileReadTools() {
        assertEquals(AgentActionType.FILE_READ, AgentActionClassifier.classify("view_file"))
        assertEquals(AgentActionType.FILE_READ, AgentActionClassifier.classify("read_resource"))
    }

    @Test
    fun classifiesCodeEditTools() {
        assertEquals(AgentActionType.CODE_EDIT, AgentActionClassifier.classify("replace_file_content"))
        assertEquals(AgentActionType.CODE_EDIT, AgentActionClassifier.classify("write_to_file"))
    }

    @Test
    fun classifiesCommandExecutionTools() {
        assertEquals(AgentActionType.COMMAND_EXEC, AgentActionClassifier.classify("run_command"))
        assertEquals(AgentActionType.COMMAND_EXEC, AgentActionClassifier.classify("manage_task"))
    }

    @Test
    fun classifiesWebSearchTools() {
        assertEquals(AgentActionType.WEB_SEARCH, AgentActionClassifier.classify("search_web"))
        assertEquals(AgentActionType.WEB_SEARCH, AgentActionClassifier.classify("read_url_content"))
    }

    @Test
    fun classifiesSubagentTools() {
        assertEquals(AgentActionType.SUBAGENT, AgentActionClassifier.classify("invoke_subagent"))
        assertEquals(AgentActionType.SUBAGENT, AgentActionClassifier.classify("manage_subagents"))
        assertEquals(AgentActionType.SUBAGENT, AgentActionClassifier.classify("send_message"))
        assertEquals(AgentActionType.SUBAGENT, AgentActionClassifier.classify("define_subagent"))
    }

    @Test
    fun classifiesCustomAndThirdPartyTools() {
        assertEquals(AgentActionType.CUSTOM_TOOL, AgentActionClassifier.classify("custom_mcp_tool"))
        assertEquals(AgentActionType.CUSTOM_TOOL, AgentActionClassifier.classify("mcp_server_query"))
    }
}
