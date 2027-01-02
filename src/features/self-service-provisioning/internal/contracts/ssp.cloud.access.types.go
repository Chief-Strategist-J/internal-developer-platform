/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD ACCESS TYPES

 1. Role:
    - One resolved, short-lived cloud credential; never serialised or logged.
 2. Invariants:
    - Zero inline comments below this header.
*/
package contracts

type CloudAccess struct {
	Provider        string `json:"-"`
	ProjectID       string `json:"-"`
	Region          string `json:"-"`
	Token           string `json:"-"`
	AccessKeyID     string `json:"-"`
	SecretAccessKey string `json:"-"`
}

func (a CloudAccess) String() string { return "CloudAccess(" + a.Provider + " credentials redacted)" }

func (a CloudAccess) GoString() string { return a.String() }
