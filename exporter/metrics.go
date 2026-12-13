package main

// 本文件只放采集函数；metric 类型、collectAll、HTTP 路由、main 都在 main.go

import (
	"encoding/binary"
	"errors"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// 磁盘使用率：读挂载进来的宿主机根分区（Statfs("/") 只能看到容器自己的 overlay）
func diskUsage() float64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs("/host/rootfs", &st); err != nil {
		log.Println("statfs:", err)
		return 0
	}
	used := st.Blocks - st.Bfree
	total := used + st.Bavail
	return float64(used) / float64(total) * 100
}

// 本质读文件
// ① 进程存活：扫挂载进来的宿主机 /proc
func processUp(name string) float64 {
	dirs, err := os.ReadDir("/host/proc")
	if err != nil {
		log.Println("readdir /host/proc:", err)
		return 0
	}
	for _, d := range dirs {
		if _, err := strconv.Atoi(d.Name()); err != nil {
			continue // 只处理数字命名的目录（PID）
		}
		data, err := os.ReadFile("/host/proc/" + d.Name() + "/comm")
		if err != nil {
			continue // 读别的用户的进程可能 Permission denied，跳过
		}
		if strings.TrimSpace(string(data)) == name {
			return 1
		}
	}
	return 0
}

// ② 端口监听：读 1 号进程视角的网络表（/proc/net/tcp 的内容按“读取者的 netns”动态生成，
//    容器直读 /host/proc/net/tcp 看到的是容器自己的 netns，看不到宿主机端口；
//    /host/proc/1/net/ 是宿主机 1 号进程的 netns，即宿主机网络表），找 LISTEN(0A)
func portUp(port int) float64 {
	// tcp = IPv4 监听表，tcp6 = IPv6，两个都查
	for _, f := range []string{"/host/proc/1/net/tcp", "/host/proc/1/net/tcp6"} {
		data, err := os.ReadFile(f)
		if err != nil {
			log.Println(f, ":", err)
			continue
		}
		for i, line := range strings.Split(string(data), "\n") {
			if i == 0 {
				continue // 跳过表头
			}
			fields := strings.Fields(line)
			if len(fields) < 4 || fields[3] != "0A" {
				continue // st == "0A" 即 LISTEN
			}
			parts := strings.Split(fields[1], ":") // "00000000:0050"
			if len(parts) < 2 {
				continue
			}
			p, err := strconv.ParseInt(parts[1], 16, 32) // 端口是十六进制
			if err != nil {
				continue
			}
			if int(p) == port {
				return 1
			}
		}
	}
	return 0
}

// ③ 时间同步：主动发 SNTP 探测包到 NTP 服务器，本机时钟与服务器偏差 < 5 秒算同步。
//    不再用 timesyncd 的标记文件：WSL 被 systemd 识别为容器（ConditionVirtualization），
//    timesyncd 永远 inactive，标记文件不会出现
func timeSyncOk() float64 {
	offset, err := ntpOffset("ntp.aliyun.com:123")
	if err != nil {
		log.Println("ntp:", err)
		return 0
	}
	if offset < 0 {
		offset = -offset
	}
	if offset < 5*time.Second {
		return 1
	}
	return 0
}

// 极简 SNTP 客户端：返回本机时钟相对 NTP 服务器的偏差
func ntpOffset(server string) (time.Duration, error) {
	req := make([]byte, 48)
	req[0] = 0x1B // LI=0, VN=3, Mode=3(client)

	conn, err := net.DialTimeout("udp", server, 3*time.Second)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second)) // 整个收发最多等 3 秒

	if _, err := conn.Write(req); err != nil {
		return 0, err
	}
	buf := make([]byte, 48)
	if _, err := conn.Read(buf); err != nil {
		return 0, err
	}

	// 响应第 40-47 字节是服务器发送时间戳：前 4 字节秒（1900 起算），后 4 字节小数
	secs := binary.BigEndian.Uint32(buf[40:44])
	frac := binary.BigEndian.Uint32(buf[44:48])
	if secs == 0 {
		return 0, errors.New("invalid ntp response")
	}
	// 1900→1970 差 2208988800 秒；小数部分换算成纳秒
	t3 := time.Unix(int64(secs)-2208988800, int64(frac)*1e9/4294967296)
	return time.Since(t3), nil
}
