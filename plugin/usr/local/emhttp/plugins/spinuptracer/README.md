**Spinup Tracer**

Records when your spinning disks wake up and which process woke them. It reads the kernel block layer and FUSE request tracing, so it sees what really reached the disk, including kernel write-back and processes that bypass user shares, and it never touches the disks itself.

Needs Unraid 7.1 or later for full attribution through user shares. The page is under Tools.
