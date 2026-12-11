package failurereport

import "github.com/QuantumNous/new-api/setting/config"

func init() {
	config.GlobalConfig.Register("failure_report_setting", &struct {
		Archive string `json:"archive"`
	}{Archive: `{"mode":"off","directory":"","max_mib":1024,"nodes":""}`})
}
