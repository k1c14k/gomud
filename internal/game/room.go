package game

import (
	"goMud/internal/vm"
	"sync"
)

type RoomRepository struct {
	mu    sync.Mutex
	rooms map[string]*vm.Object
}

var (
	instance   *RoomRepository
	instanceMu sync.Mutex
)

func getRoomRepository() *RoomRepository {
	instanceMu.Lock()
	defer instanceMu.Unlock()
	if instance == nil {
		instance = &RoomRepository{
			rooms: make(map[string]*vm.Object),
		}
	}
	return instance
}

func getOrInitializeRoom(name string) (*vm.Object, error) {
	r := getRoomRepository()
	r.mu.Lock()
	defer r.mu.Unlock()

	room, ok := r.rooms[name]
	if !ok {
		var err error
		room, err = vm.NewObject(name)
		if err != nil {
			return nil, err
		}
		r.rooms[name] = room
	}
	return room, nil
}
