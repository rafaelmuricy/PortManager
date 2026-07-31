package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

type listener struct {
	PID  int
	Name string
}

func main() {
	killShort := flag.Bool("k", false, "terminar o processo que escuta na porta")
	killLong := flag.Bool("kill", false, "terminar o processo que escuta na porta")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Uso: %s [-k|-kill|--kill] <porta>\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Mostra o processo que escuta na porta informada.\n")
		fmt.Fprintf(os.Stderr, "Com -k, -kill ou --kill, encerra esse processo.\n")
	}
	flag.Parse()

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(1)
	}

	port, err := strconv.Atoi(flag.Arg(0))
	if err != nil || port < 1 || port > 65535 {
		fmt.Fprintf(os.Stderr, "porta inválida: %q (use um número entre 1 e 65535)\n", flag.Arg(0))
		os.Exit(1)
	}

	portStr := strconv.Itoa(port)
	listeners, err := findListeners(portStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "erro ao buscar processo: %v\n", err)
		os.Exit(1)
	}
	if len(listeners) == 0 {
		fmt.Fprintf(os.Stderr, "nenhum processo escutando na porta %s\n", portStr)
		os.Exit(1)
	}

	shouldKill := *killShort || *killLong
	if shouldKill {
		for _, l := range listeners {
			if err := terminateProcess(l.PID); err != nil {
				fmt.Fprintf(os.Stderr, "erro ao encerrar PID %d: %v\n", l.PID, err)
				os.Exit(1)
			}
			fmt.Printf("processo encerrado: %s (PID %d) na porta %s\n", l.Name, l.PID, portStr)
		}
		return
	}

	for _, l := range listeners {
		fmt.Printf("porta %s → %s (PID %d)\n", portStr, l.Name, l.PID)
	}
}

func findListeners(port string) ([]listener, error) {
	switch runtime.GOOS {
	case "windows":
		return findListenersWindows(port)
	case "linux", "darwin":
		return findListenersUnix(port)
	default:
		return nil, fmt.Errorf("sistema operacional não suportado: %s", runtime.GOOS)
	}
}

func findListenersWindows(port string) ([]listener, error) {
	cmd := exec.Command("netstat", "-ano")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	seen := make(map[int]bool)
	var listeners []listener

	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.Contains(line, "LISTENING") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}

		if !addressHasPort(fields[1], port) {
			continue
		}

		pid, err := strconv.Atoi(fields[len(fields)-1])
		if err != nil || pid == 0 || seen[pid] {
			continue
		}
		seen[pid] = true

		name, _ := processNameWindows(pid)
		listeners = append(listeners, listener{PID: pid, Name: name})
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return listeners, nil
}

func findListenersUnix(port string) ([]listener, error) {
	if path, err := exec.LookPath("ss"); err == nil {
		return findListenersSS(path, port)
	}
	if path, err := exec.LookPath("lsof"); err == nil {
		return findListenersLsof(path, port)
	}
	return nil, fmt.Errorf("nenhum comando disponível (ss ou lsof)")
}

func findListenersSS(ssPath, port string) ([]listener, error) {
	cmd := exec.Command(ssPath, "-tlnp")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	seen := make(map[int]bool)
	var listeners []listener
	portSuffix := ":" + port

	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.Contains(line, portSuffix) {
			continue
		}

		pid := extractPIDFromSS(line)
		if pid == 0 || seen[pid] {
			continue
		}
		seen[pid] = true

		name, _ := processNameUnix(pid)
		listeners = append(listeners, listener{PID: pid, Name: name})
	}

	return listeners, scanner.Err()
}

func findListenersLsof(lsofPath, port string) ([]listener, error) {
	cmd := exec.Command(lsofPath, "-i", ":"+port, "-sTCP:LISTEN", "-t")
	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && len(exitErr.Stderr) == 0 {
			return nil, nil
		}
		return nil, err
	}

	seen := make(map[int]bool)
	var listeners []listener

	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		pid, err := strconv.Atoi(line)
		if err != nil || seen[pid] {
			continue
		}
		seen[pid] = true

		name, _ := processNameUnix(pid)
		listeners = append(listeners, listener{PID: pid, Name: name})
	}

	return listeners, nil
}

func extractPIDFromSS(line string) int {
	start := strings.Index(line, "pid=")
	if start == -1 {
		return 0
	}
	start += 4
	end := strings.IndexAny(line[start:], ",)")
	if end == -1 {
		end = len(line[start:])
	}
	pid, err := strconv.Atoi(line[start : start+end])
	if err != nil {
		return 0
	}
	return pid
}

func addressHasPort(addr, port string) bool {
	idx := strings.LastIndex(addr, ":")
	if idx == -1 {
		return false
	}
	return addr[idx+1:] == port
}

func processNameWindows(pid int) (string, error) {
	cmd := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/FO", "CSV", "/NH")
	output, err := cmd.Output()
	if err != nil {
		return "desconhecido", err
	}

	line := strings.TrimSpace(string(output))
	if line == "" || strings.Contains(line, "No tasks") {
		return "desconhecido", nil
	}

	parts := strings.SplitN(line, ",", 2)
	if len(parts) == 0 {
		return "desconhecido", nil
	}
	return strings.Trim(parts[0], `"`), nil
}

func processNameUnix(pid int) (string, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
	if err != nil {
		return "desconhecido", err
	}
	return strings.TrimSpace(string(data)), nil
}

func terminateProcess(pid int) error {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/F")
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
		}
		return nil
	default:
		proc, err := os.FindProcess(pid)
		if err != nil {
			return err
		}
		return proc.Kill()
	}
}
