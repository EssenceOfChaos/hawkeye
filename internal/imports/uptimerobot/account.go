package uptimerobot

// User is the account's owner and plan (GET /user/me).
type User struct {
	MonitorLimit  int `json:"monitorLimit"`
	MonitorsCount int `json:"monitorsCount"`
}
