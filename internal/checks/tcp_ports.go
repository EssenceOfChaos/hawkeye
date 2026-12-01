package checks

// RDPWarning is shown next to port 3389 in the form and the API docs. It never blocks saving.
const RDPWarning = "Remote Desktop open to the internet is a common way in for attackers. Consider putting it behind a VPN. HawkEye only checks that the port accepts connections."

// TCPPort is one port a TCP monitor may watch. Warning is empty for every port but 3389.
type TCPPort struct {
	Port    int    `json:"port"`
	Label   string `json:"label"`
	Group   string `json:"group"`
	Warning string `json:"warning,omitempty"`
}

// TCPPorts is the allowlist for TCP monitors, in the order the form shows it. The web check allowlist (safehttp.IsAllowedPort, ports 80 and 443)
// is separate and stays that way: nothing here widens it.
var TCPPorts = []TCPPort{
	{Port: 21, Label: "FTP", Group: "File transfer"},
	{Port: 990, Label: "FTPS", Group: "File transfer"},
	{Port: 22, Label: "SSH", Group: "Remote access"},
	{Port: 3389, Label: "Remote Desktop (RDP)", Group: "Remote access", Warning: RDPWarning},
	{Port: 110, Label: "POP3", Group: "Mail"},
	{Port: 143, Label: "IMAP", Group: "Mail"},
	{Port: 465, Label: "SMTP (TLS)", Group: "Mail"},
	{Port: 587, Label: "SMTP submission", Group: "Mail"},
	{Port: 993, Label: "IMAPS", Group: "Mail"},
	{Port: 995, Label: "POP3S", Group: "Mail"},
	{Port: 1433, Label: "SQL Server", Group: "Databases"},
	{Port: 3306, Label: "MySQL / MariaDB", Group: "Databases"},
	{Port: 5432, Label: "PostgreSQL", Group: "Databases"},
	{Port: 6379, Label: "Redis", Group: "Databases"},
	{Port: 27017, Label: "MongoDB", Group: "Databases"},
	{Port: 9200, Label: "Elasticsearch", Group: "Databases"},
	{Port: 5672, Label: "RabbitMQ (AMQP)", Group: "Messaging"},
	{Port: 1883, Label: "MQTT", Group: "Messaging"},
	{Port: 8883, Label: "MQTT (TLS)", Group: "Messaging"},
	{Port: 2083, Label: "cPanel", Group: "Hosting panels"},
	{Port: 2087, Label: "WHM", Group: "Hosting panels"},
	{Port: 2096, Label: "cPanel webmail", Group: "Hosting panels"},
	{Port: 3000, Label: "App server (Node and others)", Group: "Web and apps"},
	{Port: 4200, Label: "Angular app", Group: "Web and apps"},
	{Port: 5000, Label: "App server (Flask and others)", Group: "Web and apps"},
	{Port: 8000, Label: "App server (Django and others)", Group: "Web and apps"},
	{Port: 8080, Label: "Alternate web", Group: "Web and apps"},
	{Port: 8081, Label: "Alternate web", Group: "Web and apps"},
	{Port: 8443, Label: "Alternate web (TLS)", Group: "Web and apps"},
	{Port: 6443, Label: "Kubernetes API", Group: "Infrastructure"},
	{Port: 25565, Label: "Minecraft", Group: "Game servers"},
	{Port: 27015, Label: "Steam / Source", Group: "Game servers"},
}

// NeverTCPPorts are refused even on request: 23 (Telnet), 25 (spam listings), 139 and 445 (Windows file sharing), 2375 (unprotected Docker) and
// 11211 (Memcached, a known attack amplifier).
var NeverTCPPorts = []int{23, 25, 139, 445, 2375, 11211}

var tcpPortSet = func() map[int]struct{} {
	set := make(map[int]struct{}, len(TCPPorts))
	for _, p := range TCPPorts {
		set[p.Port] = struct{}{}
	}
	return set
}()

// IsTCPPort reports whether a TCP monitor may use the port.
func IsTCPPort(port int) bool {
	_, ok := tcpPortSet[port]
	return ok
}
