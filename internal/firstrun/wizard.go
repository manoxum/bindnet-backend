package firstrun

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"time"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/cert"
	"bindnet/backend/internal/hotspot/store"
	"bindnet/backend/internal/platform/config"
	"bindnet/backend/internal/platform/domain"
)

// wizard serve o assistente ate haver administrador. A porta principal so
// mostra a pagina e entrega a CA; quem grava e a porta de loopback.
func wizard(ctx context.Context, o Options) (*auth.Administrator, error) {
	fixed, err := domain.Load(ctx, o.DB)
	if err != nil {
		return nil, err
	}
	var created *auth.Administrator
	finished := make(chan struct{})
	a := &assistant{port: config.Getenv("SETUP_PORT", "8532"), caPEM: o.CAPEM, fixed: fixed,
		completed: func() { close(finished) },
		unsafe:    func(ctx context.Context) string { return oldEngine(ctx, o.Worker) },
		create: func(r *http.Request, username, password, base string) error {
			if err := domain.Save(r.Context(), o.DB, base); err != nil {
				return err
			}
			created, err = auth.Create(username, password)
			return err
		}}
	// Um ponto de acesso ja configurado poe os seus clientes atras do endereco
	// deste computador: nesse caso o assistente nao pode distinguir quem pede.
	hotspot, err := store.GetHotspotConfig(ctx, o.DB)
	if err != nil {
		return nil, err
	}
	if store.MissingHotspotRuntimeKey(hotspot) == "" {
		a.blocked = "Este Bindnet já tem um ponto de acesso configurado. Defina ADMIN_USERNAME e ADMIN_PASSWORD no ambiente e reinicie o backend."
	}

	public := http.NewServeMux()
	public.HandleFunc("GET /bindnet-setup", a.public)
	cert.RegisterPublicCA(public, o.CAPEM)
	servers := []*http.Server{
		{Addr: config.Getenv("SETUP_LISTEN", "") + ":" + a.port, Handler: a.local()},
		{Addr: config.Getenv("BACKEND_LISTEN", "") + ":" + config.Getenv("BACKEND_PORT", "8090"), Handler: public},
	}
	failed := make(chan error, len(servers))
	for _, server := range servers {
		server.ReadHeaderTimeout, server.ReadTimeout = 5*time.Second, 15*time.Second
		listener, err := net.Listen("tcp", server.Addr)
		if err != nil {
			return nil, err
		}
		defer server.Close()
		go func() {
			if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
				failed <- err
			}
		}()
	}
	siteContext, stopSite := context.WithCancel(ctx)
	siteDone := make(chan struct{})
	go func() {
		defer close(siteDone)
		keepSite(siteContext, o.Worker, proxySite())
	}()
	defer func() { stopSite(); <-siteDone }()

	select {
	case <-finished:
	case err := <-failed:
		return nil, err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	log.Println("[backend] assistente concluido")
	// A resposta final ainda esta a sair: fechar com calma antes de libertar as portas.
	closing, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for _, server := range servers {
		_ = server.Shutdown(closing)
	}
	return created, nil
}
