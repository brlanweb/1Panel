package job

import "github.com/1Panel-dev/1Panel/core/app/service"

type esim struct{}

func NewEsimJob() *esim {
	return &esim{}
}

func (e *esim) Run() {
	service.NewIEsimService().KeepAlive()
}
