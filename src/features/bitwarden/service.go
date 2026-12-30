package bitwarden

import "context"

// Service lets the interface unlock and lock the vault and choose an item. It
// never returns a secret of the vault.
type Service struct {
	vault *Vault
}

// NewService returns a service controlling vault.
func NewService(vault *Vault) *Service {
	return &Service{vault: vault}
}

// Status reports whether bw is installed, the vault unlocked, and the choices
// of the user.
func (service *Service) Status() Status {
	return service.vault.Status()
}

// SetKeepUnlocked changes how long the vault stays unlocked.
func (service *Service) SetKeepUnlocked(keep KeepUnlocked) error {
	return service.vault.SetKeepUnlocked(keep)
}

// Unlock opens the vault with the master password, which is not kept.
func (service *Service) Unlock(operationContext context.Context, masterPassword string) error {
	return service.vault.Unlock(operationContext, masterPassword)
}

// UnlockWithApp opens the vault through the Bitwarden app, with Touch ID or
// Windows Hello.
func (service *Service) UnlockWithApp(operationContext context.Context) error {
	return service.vault.UnlockWithApp(operationContext)
}

// EndUse tells that the operation the vault was unlocked for is over, which
// locks it unless the user chose to keep it unlocked.
func (service *Service) EndUse() error {
	return service.vault.EndUse()
}

// Lock forgets the session and the values read.
func (service *Service) Lock() error {
	return service.vault.Lock()
}

// Synchronize downloads the changes made to the vault on other devices.
func (service *Service) Synchronize() error {
	return service.vault.Synchronize()
}

// Items lists the items a reference can point to, without their secrets.
func (service *Service) Items() ([]ItemSummary, error) {
	return service.vault.Items()
}
