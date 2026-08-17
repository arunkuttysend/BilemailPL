package batch_mail

import (
	"strings"
	"testing"

	"billionmail-core/internal/model/entity"

	"github.com/stretchr/testify/assert"
)

func TestSelectContactsByEmail(t *testing.T) {
	tests := []struct {
		name    string
		rows    []*entity.Contact
		groupId int
		// expected contact ID per lower-cased email
		expected map[string]int
	}{
		{
			name:     "no rows",
			rows:     nil,
			groupId:  7,
			expected: map[string]int{},
		},
		{
			name: "newest row wins when no group is requested",
			rows: []*entity.Contact{
				{Id: 2, Email: "a@example.com", GroupId: 3, CreateTime: 200},
				{Id: 1, Email: "a@example.com", GroupId: 4, CreateTime: 100},
			},
			groupId:  0,
			expected: map[string]int{"a@example.com": 2},
		},
		{
			name: "group match beats a newer row outside the group",
			rows: []*entity.Contact{
				{Id: 2, Email: "a@example.com", GroupId: 4, CreateTime: 200},
				{Id: 1, Email: "a@example.com", GroupId: 7, CreateTime: 100},
			},
			groupId:  7,
			expected: map[string]int{"a@example.com": 1},
		},
		{
			name: "newest of several group matches wins",
			rows: []*entity.Contact{
				{Id: 3, Email: "a@example.com", GroupId: 7, CreateTime: 300},
				{Id: 2, Email: "a@example.com", GroupId: 7, CreateTime: 200},
			},
			groupId:  7,
			expected: map[string]int{"a@example.com": 3},
		},
		{
			name: "falls back to newest when nothing matches the group",
			rows: []*entity.Contact{
				{Id: 2, Email: "a@example.com", GroupId: 4, CreateTime: 200},
				{Id: 1, Email: "a@example.com", GroupId: 5, CreateTime: 100},
			},
			groupId:  7,
			expected: map[string]int{"a@example.com": 2},
		},
		{
			name: "emails are keyed case-insensitively",
			rows: []*entity.Contact{
				{Id: 2, Email: "A@Example.COM", GroupId: 7, CreateTime: 200},
				{Id: 1, Email: "a@example.com", GroupId: 4, CreateTime: 100},
			},
			groupId:  7,
			expected: map[string]int{"a@example.com": 2},
		},
		{
			name: "distinct emails are kept apart",
			rows: []*entity.Contact{
				{Id: 2, Email: "b@example.com", GroupId: 7, CreateTime: 200},
				{Id: 1, Email: "a@example.com", GroupId: 7, CreateTime: 100},
			},
			groupId:  7,
			expected: map[string]int{"a@example.com": 1, "b@example.com": 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectContactsByEmail(tt.rows, tt.groupId)

			assert.Len(t, got, len(tt.expected))
			for email, wantId := range tt.expected {
				contact, ok := got[email]
				assert.True(t, ok, "missing contact for %s", email)
				assert.Equal(t, wantId, contact.Id)
			}
		})
	}
}

func TestBuildMessageIDUpdate(t *testing.T) {
	t.Run("empty map produces no statement", func(t *testing.T) {
		sql, args := buildMessageIDUpdate(nil)
		assert.Equal(t, "", sql)
		assert.Nil(t, args)

		sql, args = buildMessageIDUpdate(map[int]string{})
		assert.Equal(t, "", sql)
		assert.Nil(t, args)
	})

	t.Run("single recipient", func(t *testing.T) {
		sql, args := buildMessageIDUpdate(map[int]string{42: "<abc@mail.test>"})

		assert.Equal(t, "UPDATE recipient_info SET message_id = CASE id WHEN ? THEN ? END WHERE id IN (?)", sql)
		// angle brackets are stripped so tracking can match the logged Message-ID
		assert.Equal(t, []interface{}{42, "abc@mail.test", 42}, args)
	})

	t.Run("placeholder count matches argument count", func(t *testing.T) {
		messageIds := map[int]string{1: "a@m", 2: "b@m", 3: "c@m"}

		sql, args := buildMessageIDUpdate(messageIds)

		assert.Equal(t, strings.Count(sql, "?"), len(args))
		// 2 placeholders per CASE arm plus 1 per ID in the IN list
		assert.Equal(t, len(messageIds)*3, len(args))
		assert.Equal(t, len(messageIds), strings.Count(sql, " WHEN ? THEN ?"))
	})

	t.Run("every id is paired with its own message id", func(t *testing.T) {
		messageIds := map[int]string{7: "<seven@m>", 9: "<nine@m>"}

		sql, args := buildMessageIDUpdate(messageIds)

		// CASE arms occupy the first 2*len entries as (id, messageID) pairs
		pairs := map[int]string{}
		for i := 0; i < len(messageIds)*2; i += 2 {
			pairs[args[i].(int)] = args[i+1].(string)
		}
		assert.Equal(t, map[int]string{7: "seven@m", 9: "nine@m"}, pairs)

		// the trailing entries are the IN-list ids
		inList := args[len(messageIds)*2:]
		assert.Len(t, inList, len(messageIds))
		assert.ElementsMatch(t, []interface{}{7, 9}, inList)

		assert.True(t, strings.HasSuffix(sql, " END WHERE id IN (?,?)"))
	})
}
