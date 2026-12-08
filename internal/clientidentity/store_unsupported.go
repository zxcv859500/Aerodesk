//go:build !windows

package clientidentity

func (s *Store) LoadOrCreate() (*Identity, error) { return nil, ErrUnsupported }
func (s *Store) Load() (*Identity, error)         { return nil, ErrUnsupported }
func (s *Store) Delete() error                    { return ErrUnsupported }
