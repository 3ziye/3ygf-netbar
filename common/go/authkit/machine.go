package authkit

import (
	"strconv"
	"time"
)

// MachineSigMaxSkew is the allowed clock skew (seconds) for machine request signatures.
const MachineSigMaxSkew = 300

// MachineSign returns the HMAC signature for a machine-scoped request:
// HMAC-SHA256(secret, "nb-machine\n"+action+"\n"+machineID+"\n"+ts).
func MachineSign(secret, action, machineID string, ts int64) string {
	msg := "nb-machine\n" + action + "\n" + machineID + "\n" + strconv.FormatInt(ts, 10)
	return Sign(secret, msg)
}

// VerifyMachineSign verifies a machine request signature within the allowed timestamp window.
func VerifyMachineSign(secret, action, machineID, ts, sig string) bool {
	if secret == "" || machineID == "" || sig == "" {
		return false
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	now := time.Now().Unix()
	if now-unix > MachineSigMaxSkew || unix-now > MachineSigMaxSkew {
		return false
	}
	return Equal(MachineSign(secret, action, machineID, unix), sig)
}
