//go:build !windows

package cdp

type processJob struct{}

func attachProcessJob(pid int) *processJob {
	return nil
}

func (j *processJob) Close() {}
