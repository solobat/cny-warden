package app

import (
	"testing"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

func TestNormalizeFinancialReportOutputValidatesSourcesAndPages(t *testing.T) {
	input := reportAnalysisInput{
		Report: domain.CompanyReport{
			ID: "report:1", Code: "000333", Name: "测试公司", Title: "2026年一季度报告",
			URL: "https://static.cninfo.com.cn/finalpage/test.PDF", DisclosureDate: "20260430",
		},
		Sources: []aiEvidenceSource{
			{ID: "report:1", Type: "periodic_report", Title: "2026年一季度报告", URL: "https://static.cninfo.com.cn/finalpage/test.PDF", Excerpt: "[PAGE 3]\n合并资产负债表"},
			{ID: "metric:1", Type: "financial_metric", Title: "财务指标"},
		},
	}
	payload := []byte(`{
		"overallDirection":"stable",
		"confidence":"medium",
		"executiveSummary":"经营整体稳定，但季度附注有限。",
		"scope":{"period":"2026Q1","statementBasis":"consolidated","auditStatus":"unaudited","comparisonBasis":"上年同期"},
		"sections":[
			{"key":"strategy_resource_allocation","status":"positive","summary":"资源结构稳定","evidence":[{"sourceId":"report:1","fact":"资产结构保持稳定","page":3}]},
			{"key":"profit_quality","status":"negative","summary":"引用页码无效","evidence":[{"sourceId":"report:1","fact":"无法核验","page":99}]}
		],
		"redFlags":[{"severity":"high","title":"虚构风险","explanation":"无真实来源","evidence":[{"sourceId":"invented","fact":"编造","page":1}]}],
		"questions":["半年报补充现金流解释"],
		"limitations":["季度报告附注有限"]
	}`)
	analysis, err := normalizeFinancialReportOutput(payload, input, "deepseek-test", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Sections) != 7 {
		t.Fatalf("all seven sections are required: %#v", analysis.Sections)
	}
	if analysis.Sections[0].Status != "positive" || len(analysis.Sections[0].Evidence) != 1 || analysis.Sections[0].Evidence[0].Page != 3 {
		t.Fatalf("valid page evidence should pass: %#v", analysis.Sections[0])
	}
	if analysis.Sections[2].Status != "uncertain" || len(analysis.Sections[2].Evidence) != 0 {
		t.Fatalf("invalid report page must be rejected: %#v", analysis.Sections[2])
	}
	if len(analysis.RedFlags) != 0 {
		t.Fatalf("unsupported red flag must be rejected: %#v", analysis.RedFlags)
	}
}
