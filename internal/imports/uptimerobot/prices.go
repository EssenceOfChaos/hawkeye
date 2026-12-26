package uptimerobot

// Price is one UptimeRobot plan as its pricing page lists it: the plan's name, the monitors it comes with and its monthly price in US cents.
type Price struct {
	Plan         string `json:"plan"`
	Monitors     int    `json:"monitors"`
	MonthlyCents int    `json:"monthly_cents"`
}

// PriceList is UptimeRobot's plans and when they were read from its pricing page.
type PriceList struct {
	CheckedOn string  `json:"checked_on"` // YYYY-MM-DD
	Source    string  `json:"source"`
	Plans     []Price `json:"plans"`
}

// Prices is what UptimeRobot's pricing page (https://uptimerobot.com/pricing/) said on CheckedOn, billed monthly. The page shows the monthly
// price struck through beside the yearly one: switch it to Monthly before reading a price (on 2026-11-29: $12, $24 and $33 a month billed
// yearly). The import's price comparison reads it, and the comparison pages state the same prices (UPTIMEROBOT in web/src/seo.ts, which
// src/seo.test.ts checks against web/src/uptimerobotPrices.json, written from this by TestWebsitePricesMatch). Check the page again, and move
// CheckedOn here and there, whenever a comparison page is edited: the import stops comparing prices 90 days after CheckedOn (imports.MaxPriceAge).
var Prices = PriceList{
	CheckedOn: "2026-11-29",
	Source:    "https://uptimerobot.com/pricing/",
	Plans: []Price{
		{Plan: "Solo", Monitors: 10, MonthlyCents: 1300},
		{Plan: "Solo", Monitors: 50, MonthlyCents: 2800},
		{Plan: "Team", Monitors: 100, MonthlyCents: 3900},
	},
}
