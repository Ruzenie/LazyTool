import Testing
@testable import LazyToolCore

@Suite("Markdown Block Parser Tests")
struct MarkdownBlockAdvancedTests {
    @Test("parses fenced code blocks and tables as structured blocks")
    func parsesCodeAndTableBlocks() {
        let blocks = MarkdownBlock.parse("""
        ## 技术方案

        ```python
        class Agent:
            pass
        ```

        | 架构模式 | 代表框架 |
        | --- | --- |
        | Loop | OpenAI Agents SDK |
        | Graph | LangGraph |
        """)

        #expect(blocks == [
            .heading(level: 2, text: "技术方案"),
            .codeBlock(language: "python", code: "class Agent:\n    pass"),
            .table(
                headers: ["架构模式", "代表框架"],
                rows: [
                    ["Loop", "OpenAI Agents SDK"],
                    ["Graph", "LangGraph"]
                ]
            )
        ])
    }

    @Test("parses quotes and list continuations")
    func parsesQuotesAndListContinuations() {
        let blocks = MarkdownBlock.parse("""
        > 先验证问题边界
        > 再执行搜索

        1. 规划与决策
           根据中间结果动态调整执行顺序
        - 工具定义
          封装外部 API
        """)

        #expect(blocks == [
            .quote("先验证问题边界\n再执行搜索"),
            .numbered(level: 0, number: 1, text: "规划与决策 根据中间结果动态调整执行顺序"),
            .bullet(level: 0, text: "工具定义 封装外部 API")
        ])
    }
}
