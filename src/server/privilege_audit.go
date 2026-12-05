package server

import "log"

func warnIgnoredUserAuditGroup(userMode bool) {
	if userMode {
		log.Printf("WARNING: server.logs.audit.group is ignored in user mode; audit log permissions remain private")
	}
}
