package types

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/stdlib"
)

type NetCallKind string

const (
	NetCallListenTCP        NetCallKind = NetCallKind(stdlib.CallNetListenTCP)
	NetCallListenerPort     NetCallKind = NetCallKind(stdlib.CallNetListenerPort)
	NetCallAccept           NetCallKind = NetCallKind(stdlib.CallNetAccept)
	NetCallCloseListener    NetCallKind = NetCallKind(stdlib.CallNetCloseListener)
	NetCallDialTCP          NetCallKind = NetCallKind(stdlib.CallNetDialTCP)
	NetCallSetTimeoutMillis NetCallKind = NetCallKind(stdlib.CallNetSetTimeoutMillis)
	NetCallWrite            NetCallKind = NetCallKind(stdlib.CallNetWrite)
	NetCallWriteString      NetCallKind = NetCallKind(stdlib.CallNetWriteString)
	NetCallRead             NetCallKind = NetCallKind(stdlib.CallNetRead)
	NetCallReadString       NetCallKind = NetCallKind(stdlib.CallNetReadString)
	NetCallClose            NetCallKind = NetCallKind(stdlib.CallNetClose)
	NetCallBindUDP          NetCallKind = NetCallKind(stdlib.CallNetBindUDP)
	NetCallUDPPort          NetCallKind = NetCallKind(stdlib.CallNetUDPPort)
	NetCallUDPSetTimeout    NetCallKind = NetCallKind(stdlib.CallNetUDPSetTimeout)
	NetCallUDPSendTo        NetCallKind = NetCallKind(stdlib.CallNetUDPSendTo)
	NetCallUDPRecv          NetCallKind = NetCallKind(stdlib.CallNetUDPRecv)
	NetCallCloseUDP         NetCallKind = NetCallKind(stdlib.CallNetCloseUDP)
	NetCallHTTPGet          NetCallKind = NetCallKind(stdlib.CallNetHTTPGet)
	NetCallHTTPPost         NetCallKind = NetCallKind(stdlib.CallNetHTTPPost)
	NetCallHTTPRequest      NetCallKind = NetCallKind(stdlib.CallNetHTTPRequest)
	NetCallResponseStatus   NetCallKind = NetCallKind(stdlib.CallNetResponseStatus)
	NetCallResponseBody     NetCallKind = NetCallKind(stdlib.CallNetResponseBody)
	NetCallResponseHeader   NetCallKind = NetCallKind(stdlib.CallNetResponseHeader)
	NetCallResponseHeaders  NetCallKind = NetCallKind(stdlib.CallNetResponseHeaders)
)

type NetCallSig struct {
	Kind NetCallKind
}

func (c *checker) registerNetStructs() {
	structs := []struct {
		name    string
		display string
	}{
		{"trux_net_conn", "net.Conn"},
		{"trux_net_listener", "net.Listener"},
		{"trux_net_udp", "net.UdpConn"},
		{"trux_net_response", "net.Response"},
	}
	for _, s := range structs {
		if _, ok := c.info.Structs[s.name]; !ok {
			c.info.Structs[s.name] = StructSig{
				Name:        s.name,
				DisplayName: s.display,
				Fields:      nil,
				FieldMap:    map[string]ast.Type{},
			}
		}
	}
}
