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

    @Test("inline strong emphasis handles Chinese text without leaking markers")
    func inlineStrongEmphasisHandlesChineseTextWithoutLeakingMarkers() {
        let attributed = MarkdownInlineParser.attributedString("通过**检索增强生成（RAG）**将知识库（PDF、网页）幻觉[6]")

        #expect(String(attributed.characters) == "通过检索增强生成（RAG）将知识库（PDF、网页）幻觉[6]")
    }

    @Test("inline strong emphasis handles multiple adjacent spans")
    func inlineStrongEmphasisHandlesMultipleAdjacentSpans() {
        let attributed = MarkdownInlineParser.attributedString("建立 **AI 就绪数据管道**，调用__外部工具或数据源__[1]。")

        #expect(String(attributed.characters) == "建立 AI 就绪数据管道，调用外部工具或数据源[1]。")
    }
}
