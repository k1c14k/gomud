package net

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"net"
	"sync"

	"github.com/sirupsen/logrus"
)

type ConnectionCommandType int

const (
	SendData ConnectionCommandType = iota
	StartCompression
	StopCompression
	CloseConnection
)

type ConnectionCommand struct {
	command ConnectionCommandType
	data    []byte
}

type ConnectionRead struct {
	length int
	data   []byte
}

type ZLibContext struct {
	zLibWriter *zlib.Writer
	payload    *bytes.Buffer
}

func NewZLibContext() ZLibContext {
	buf := &bytes.Buffer{}
	return ZLibContext{
		zLibWriter: zlib.NewWriter(buf),
		payload:    buf,
	}
}

func (z ZLibContext) Compress(data []byte) []byte {
	_, err := z.zLibWriter.Write(data)
	if err != nil {
		logrus.Error("Error compressing data:", err)
		return nil
	}
	err = z.zLibWriter.Flush()
	if err != nil {
		logrus.Error("Error flushing data:", err)
		return nil
	}
	out := make([]byte, z.payload.Len())
	copy(out, z.payload.Bytes())
	z.payload.Reset()
	return out
}

type Connection struct {
	conn        net.Conn
	command     chan ConnectionCommand
	read        chan ConnectionRead
	compressed  bool
	zlibContext ZLibContext
	done        chan struct{}
	closeOnce   sync.Once
}

func (c *Connection) closeAll() {
	c.closeOnce.Do(func() {
		close(c.done)
		_ = c.conn.Close()
	})
}

func (c *Connection) HandleConnection() {
	go c.handleAsyncWrite()
	go c.handleAsyncRead()
}

func (c *Connection) handleAsyncWrite() {
	defer c.closeAll()
	for {
		select {
		case <-c.done:
			return
		case command, ok := <-c.command:
			if !ok {
				return
			}
			switch command.command {
			case SendData:
				if !c.sendData(command.data) {
					return
				}
			case StartCompression:
				c.zlibContext = NewZLibContext()
				c.compressed = true
			case StopCompression:
				c.compressed = false
			case CloseConnection:
				return
			}
		}
	}
}

func (c *Connection) handleAsyncRead() {
	defer func() {
		c.closeAll()
		close(c.read)
	}()
	for {
		buf := make([]byte, 1024)
		length, err := c.conn.Read(buf)
		if err != nil {
			logrus.Debug("Connection closed/read error:", err)
			return
		}
		if length == 0 {
			continue
		}
		logrus.Debug("Data received: " + hex.EncodeToString(buf[:length]))
		select {
		case c.read <- ConnectionRead{length: length, data: buf[:length]}:
		case <-c.done:
			return
		}
	}
}

func (c *Connection) sendData(data []byte) bool {
	var payload []byte
	if c.compressed {
		payload = c.zlibContext.Compress(data)
	} else {
		payload = data
	}
	if len(payload) == 0 {
		return true
	}
	_, err := c.conn.Write(payload)
	if err != nil {
		logrus.Debug("Error writing data:", err)
		return false
	}
	return true
}

func NewConnection(conn net.Conn, command chan ConnectionCommand, read chan ConnectionRead) *Connection {
	return &Connection{
		conn:       conn,
		command:    command,
		read:       read,
		compressed: false,
		done:       make(chan struct{}),
	}
}
