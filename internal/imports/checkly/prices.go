package checkly

// PlanPrice is one Checkly plan as its pricing page lists it: the monthly price in US cents, and the uptime monitors and API check runs it
// comes with. A plan whose UptimeMonitors or APIRuns is 0 hasn't had them read, so it can't be priced (listPrice).
type PlanPrice struct {
	Plan           string `json:"plan"`
	MonthlyCents   int    `json:"monthly_cents"`
	UptimeMonitors int    `json:"uptime_monitors,omitempty"`
	APIRuns        int    `json:"api_runs,omitempty"`
}

// AddonPrice is one tier of an add-on: communicate (status pages) or resolve (AI).
type AddonPrice struct {
	Addon        string `json:"addon"`
	Tier         string `json:"tier"`
	MonthlyCents int    `json:"monthly_cents"`
}

// PriceList is Checkly's prices and when they were read from its pricing page.
type PriceList struct {
	CheckedOn               string       `json:"checked_on"` // YYYY-MM-DD
	Source                  string       `json:"source"`
	Plans                   []PlanPrice  `json:"plans"`
	Addons                  []AddonPrice `json:"addons"`
	PrepaidPer10kCents      int          `json:"prepaid_per_10k_cents"`       // extra API runs bought ahead, the lower of its two rates
	ExtraMonitorsPer25Cents int          `json:"extra_monitors_per_25_cents"` // extra uptime monitors
}

// Prices is what Checkly's pricing page (https://www.checklyhq.com/pricing/) said on CheckedOn, billed monthly. The page loads on Annually,
// whose rates are lower: switch it to Monthly before reading a price. The import's price comparison reads it, and the website states the same
// prices (CHECKLY in web/src/seo.ts, which src/seo.test.ts checks against web/src/checklyPrices.json, written from this by
// TestChecklyWebsitePricesMatch). Check the page again, and move CheckedOn here and there, whenever a comparison page is edited: the import
// stops comparing prices 90 days after CheckedOn (imports.MaxPriceAge).
var Prices = PriceList{
	CheckedOn: "2026-12-26",
	Source:    "https://www.checklyhq.com/pricing/",
	Plans: []PlanPrice{
		{Plan: "Starter", MonthlyCents: 2900, UptimeMonitors: 50, APIRuns: 25_000},
		{Plan: "Team", MonthlyCents: 8000}, // what it includes hasn't been read, so Team accounts see no savings yet
	},
	Addons: []AddonPrice{
		{Addon: "communicate", Tier: "hobby"},
		{Addon: "communicate", Tier: "starter", MonthlyCents: 1200},
		{Addon: "communicate", Tier: "team", MonthlyCents: 3400},
		{Addon: "resolve", Tier: "hobby"},
		{Addon: "resolve", Tier: "starter", MonthlyCents: 1900},
		{Addon: "resolve", Tier: "team", MonthlyCents: 4900},
	},
	PrepaidPer10kCents:      200,
	ExtraMonitorsPer25Cents: 1000,
}
