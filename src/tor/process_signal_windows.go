package tor

import "os"

func terminateChild(process *os.Process) error {
	return process.Signal(os.Interrupt)
}
