package vec

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPushAppends(t *testing.T) {
	assert.Equal(t, Vec[int]{1, 2}, New[int]().Push(1).Push(2))
}

func TestDeleteFuncRemovesMatchingValues(t *testing.T) {
	v := Vec[int]{1, 2, 3, 4}
	isEven := func(n int) bool { return n%2 == 0 }
	assert.Equal(t, Vec[int]{1, 3}, v.DeleteFunc(isEven))
}
