package main

import _ "embed"

// licenseLine is the agent's own license, printed by `hawkeye-agent licenses` and logged on start (docs/legal-placeholders.md, "The private
// location agent's license").
const licenseLine = "Copyright HawkEye Observer, a limited liability company. Licensed under the HawkEye Terms: https://hawkeye.observer/terms"

// notices are the licenses of the third-party code built into the agent, which their terms require to travel with every copy.
// TestTheNoticesCoverEveryModule keeps the file in step with what the agent links.
//
//go:embed THIRD_PARTY_NOTICES.txt
var notices string
