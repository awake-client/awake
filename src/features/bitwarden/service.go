package bitwarden

// Service lets the interface unlock and lock the vault. It never returns a
// value of the vault.
type Service struct {
	vault *Vault
}

// NewService returns a service controlling vault.
func NewService(vault *Vault) *Service {
	return &Service{vault: vault}
}

// Status reports whether bw is installed and the vault unlocked.
func (service *Service) Status() Status {
	return service.vault.Status()
}

// Unlock opens the vault with the master password, which is not kept.
func (service *Service) Unlock(masterPassword string) error {
	return service.vault.Unlock(masterPassword)
}

// UnlockWithApp opens the vault through the Bitwarden app, with Touch ID or
// Windows Hello.
func (service *Service) UnlockWithApp() error {
	return service.vault.UnlockWithApp()
}

// Lock forgets the session and the values read.
func (service *Service) Lock() {
	service.vault.Lock()
}

// Synchronize downloads the changes made to the vault on other devices.
func (service *Service) Synchronize() error {
	return service.vault.Synchronize()
}
