package main

import (
	"fmt"
	"log"
	"net/http"
	"sort"
)

// metric 表示一条采集指标：名字 + 数值
type metric struct {
	name  string
	value float64
}

func collectAll() []metric {
	var ms []metric
	ms = append(ms, metric{"disk_usage_percent", diskUsage()})
	ms = append(ms, metric{"nginx_process_up", processUp("nginx")})
	ms = append(ms, metric{"port_80_up", portUp(80)})
	ms = append(ms, metric{"time_sync_ok", timeSyncOk()})

	//  按名字排序（保证输出稳定，方便对比两次抓取）
	sort.Slice(ms, func(i, j int) bool { return ms[i].name < ms[j].name })
	return ms
}

func metricsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	for _, m := range collectAll() {
		fmt.Fprintf(w, "# HELP %s Go巡检指标\n", m.name)
		fmt.Fprintf(w, "# TYPE %s gauge\n", m.name)
		fmt.Fprintf(w, "%s %.2f\n", m.name, m.value)
	}
}

// main() 路由 + ListenAndServe
func main() {
	http.HandleFunc("/metrics", metricsHandler)
	fmt.Println("exporter listening on :9105")
	log.Fatal(http.ListenAndServe(":9105", nil))
}
