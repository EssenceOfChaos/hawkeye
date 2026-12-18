package privatelocations

import "hawkeye/internal/agentversion"

// MinAgentVersion is the oldest agent HawkEye still serves (agentversion.Min).
const MinAgentVersion = agentversion.Min

// TooOld reports whether an agent version is below MinAgentVersion (agentversion.TooOld).
func TooOld(v string) bool { return agentversion.TooOld(v) }
