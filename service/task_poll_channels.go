package service

import "github.com/QuantumNous/new-api/model"

// An upstream ID is unique only for one channel. Batch parsing, progress and
// settlement receive the same channel-local index as the credential used to poll.
type channelPollBatch struct {
	ids   []string
	tasks map[string]*model.Task
}

type channelPollBatches map[int]*channelPollBatch

func (b channelPollBatches) add(task *model.Task, upstreamID string) {
	batch := b[task.ChannelId]
	if batch == nil {
		batch = &channelPollBatch{tasks: make(map[string]*model.Task)}
		b[task.ChannelId] = batch
	}
	batch.ids = append(batch.ids, upstreamID)
	batch.tasks[upstreamID] = task
}

// Existing single-task and batch callers already hold explicit lists and an
// unambiguous index. Preserve their API and order.
func explicitPollBatches(channelIDs map[int][]string, tasks map[string]*model.Task) channelPollBatches {
	batches := make(channelPollBatches, len(channelIDs))
	for channel, ids := range channelIDs {
		batches[channel] = &channelPollBatch{ids: ids, tasks: tasks}
	}
	return batches
}
