import os
import sys
import torch

# A RunPod or Modal container has a share of its host's CPUs, but PyTorch starts a thread for each
# CPU of the host.  On a host with many CPUs, those threads compete for the container's share and
# are stopped whenever it is used up.  This is the likely reason that the CPU steps of N2MGUPNG on
# 2026-12-18 took up to 40 times as long as usual (36 minutes instead of 1 to build the tensors).

def availableCPUs():
    """The CPUs this process may use.  os.cpu_count() is the host's count, which in a RunPod or
    Modal container can be far more than the job's share, so the cgroup's CPU quota comes first."""
    try:
        with open('/sys/fs/cgroup/cpu.max') as f:  # cgroup v2: "<quota> <period>", or "max <period>"
            quota, period = f.read().split()
        if quota != 'max':
            return max(1, int(quota) // int(period))
    except (OSError, ValueError):
        pass
    try:
        with open('/sys/fs/cgroup/cpu/cpu.cfs_quota_us') as f:  # cgroup v1; -1 means no quota
            quota = int(f.read())
        with open('/sys/fs/cgroup/cpu/cpu.cfs_period_us') as f:
            period = int(f.read())
        if quota > 0:
            return max(1, quota // period)
    except (OSError, ValueError):
        pass
    if hasattr(os, 'sched_getaffinity'):
        return len(os.sched_getaffinity(0))
    return os.cpu_count() or 1

def limitThreads():
    """Limits PyTorch to the CPUs this process may use; it never raises PyTorch's own number.  The
    numbers go to stderr, because qa_align.py's stdout carries its results."""
    cpus = availableCPUs()
    before = torch.get_num_threads()
    if before > cpus:
        torch.set_num_threads(cpus)
    print(f"CPU threads: host CPUs {os.cpu_count()}, available {cpus}, "
          f"torch threads {before} -> {torch.get_num_threads()}", file=sys.stderr, flush=True)
