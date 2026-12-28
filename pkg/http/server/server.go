package server

import (
	"context"
	"fmt"
	"net"
	"net/http"

	"github.com/golang/glog"
	"github.com/ottogroup/penelope/pkg/config"
)

type Server interface {
	Run(context.Context) error
}

func CreateServer(handler http.Handler) Server {
	return &defaultServer{handler}
}

type defaultServer struct {
	handler http.Handler
}

func listenAddress() string {
	port := "8080"
	if config.LocalPort.Exist() {
		port = config.LocalPort.MustGet()
	} else if config.PlatformPort.Exist() {
		port = config.PlatformPort.MustGet()
	}
	return net.JoinHostPort(config.LocalHost.GetOrDefault(""), port)
}

func (s *defaultServer) Run(context.Context) error {
	addr := listenAddress()
	glog.Infoln("Starting app server on", addr)

	if err := http.ListenAndServe(addr, s.handler); err != nil {
		return fmt.Errorf("could not start http server. err: %s", err)
	}

	return nil
}
