// Command walkflow installs the Checkpoint A walk fixtures in an existing,
// migrated datastore: a second flow template (with a node-declared resource
// and an approval gate) and one every-minute schedule rule. Walk-run helper
// for the real-machine walkthroughs; not part of the shipped platform (the
// platform has no in-code seeding).
package main

import (
	"flag"
	"fmt"
	"log"

	"looplite/internal/credcrypt"
	"looplite/internal/domain"
	"looplite/internal/repo"
)

func main() {
	dsn := flag.String("db", "", "datastore DSN (SQLite file)")
	disable := flag.String("disable", "", "schedule rule id to disable instead of installing fixtures")
	flag.Parse()
	if *dsn == "" {
		log.Fatal("-db is required")
	}
	keyring, err := credcrypt.FromEnv()
	if err != nil {
		log.Fatal(err)
	}
	store, err := repo.Connect(*dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	store.SetCredentialKeyring(keyring)

	if *disable != "" {
		rule, found := store.ScheduleRule(*disable)
		if !found {
			log.Fatalf("schedule rule %s not found", *disable)
		}
		rule.Enabled = false
		if err := store.PutScheduleRule(rule); err != nil {
			log.Fatal(err)
		}
		fmt.Println("disabled schedule rule", *disable)
		return
	}

	def := domain.WorkflowDefinition{
		ID:          "walk-report-flow",
		Name:        "走查-巡检报告流",
		Description: "Checkpoint A 走查用第二条流程:agent 节点声明仓库资源并带两条验收,后接人工关口。",
		Nodes: []domain.WorkflowNode{
			{
				ID: "report", Name: "巡检报告", Type: "agent", Role: "巡检",
				RolePrompt:  "你负责巡检并交付一份报告。",
				TaskPrompt:  "按需求完成巡检,产出报告并在工单里留链接;引用的检查项逐条留痕。",
				Acceptance: []domain.AcceptanceItem{
					{ID: "wr1", Title: "巡检步骤留痕", Detail: "巡检做了什么、看了哪些项,逐条可追溯。", Required: true},
					{ID: "wl1", Title: "报告链接有效", Detail: "工单产出的报告链接可打开且指向本次巡检。", Required: true},
				},
				RequiredResources: []domain.ResourceRef{{Type: "skill", ID: "walk-pack"}},
			},
			{
				ID: "close", Name: "关闭确认", Type: "approval",
				TaskPrompt:  "逐条核对验收条件与产出后通过或驳回。",
				Acceptance: []domain.AcceptanceItem{
					{ID: "wa1", Title: "关口复核通过", Detail: "关口逐条复核通过。", Required: true},
				},
			},
		},
		Edges: []domain.WorkflowEdge{{Source: "report", Target: "close", When: "success"}},
	}
	published, err := store.PublishFlowTemplate(def, "walk")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("published template", published.ID, "v", published.Version)

	rule := domain.ScheduleRule{
		ID: "walk-tick", Cron: "* * * * *", Enabled: true,
		ProjectID: "walk-proj", Title: "定时巡检报告",
		FlowTemplateID: "walk-report-flow",
	}
	if err := store.PutScheduleRule(rule); err != nil {
		log.Fatal(err)
	}
	fmt.Println("installed schedule rule", rule.ID)
}
