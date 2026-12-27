package imports

// SourceInfo is what the shared import code says about a service: its ID in a preview and an audit entry, its name in a sentence, and the
// page in HawkEye where its key is pasted.
type SourceInfo struct{ ID, Name, Path string }

// sources are the services HawkEye imports from. The web app has the same names (serviceName in web/src/imports.ts).
var sources = []SourceInfo{
	{ID: "uptimerobot", Name: "UptimeRobot", Path: "/monitors/import/uptimerobot"},
	{ID: "checkly", Name: "Checkly", Path: "/monitors/import/checkly"},
}

// SourceByID finds a service by its ID.
func SourceByID(id string) (SourceInfo, bool) {
	for _, s := range sources {
		if s.ID == id {
			return s, true
		}
	}
	return SourceInfo{}, false
}

// UnreadableText says that the credentials read from a service couldn't be opened; what to do next follows it.
func UnreadableText(s SourceInfo) string {
	return "The passwords and addresses read from " + s.Name + " couldn't be opened, so nothing was imported."
}
