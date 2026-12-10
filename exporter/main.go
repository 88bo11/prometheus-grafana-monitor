package main

import (
	"fmt"
	"log"
	"net/http"
	"syscall"
)

// 返回根分区使用率百分比

func diskUsage() float64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs("/", &st); err != nil {
		log.Println("statfs:", err)
		return 0
	}
	used := st.Blocks - st.Bfree
	total := used + st.Bavail
	return float64(used) / float64(total) * 100
}

// 2: Prometheus 格式的 metrics handler
func metricsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "# HELP disk_usage_percent 根分区使用率百分比\n")
	fmt.Fprintf(w, "# TYPE disk_usage_percent gauge\n")
	fmt.Fprintf(w, "disk_usage_percent %.2f\n", diskUsage())
}

// 3: 注册路由并启动服务
func main() {
	http.HandleFunc("/metrics", metricsHandler)
	fmt.Println("exporter listening on :9105")
	log.Fatal(http.ListenAndServe(":9105", nil))
}
