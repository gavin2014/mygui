<script>
  import { onMount } from 'svelte';

  let newTask = '';
  let tasks = [];
  let completedTasks = [];

  onMount(() => {
    // 从本地存储加载任务
    const savedTasks = localStorage.getItem('tasks');
    const savedCompletedTasks = localStorage.getItem('completedTasks');
    if (savedTasks) tasks = JSON.parse(savedTasks).map(task => ({ ...task, isEditing: false }));
    if (savedCompletedTasks) completedTasks = JSON.parse(savedCompletedTasks);
  });

  function addTask() {
    if (!newTask.trim()) return;
    const task = {
      id: Date.now(),
      content: newTask,
      createTime: new Date().toLocaleString(),
      isEditing: false
    };
    tasks = [task, ...tasks];
    newTask = '';
    saveTasks();
  }

  function toggleTaskCompletion(taskId, isComplete) {
    if (isComplete) {
      const taskToRevert = completedTasks.find(t => t.id === taskId);
      if (!taskToRevert) return;
      delete taskToRevert.completeTime;
      tasks = [taskToRevert, ...tasks];
      completedTasks = completedTasks.filter(t => t.id !== taskId);
    } else {
      const taskToComplete = tasks.find(t => t.id === taskId);
      if (!taskToComplete) return;
      taskToComplete.completeTime = new Date().toLocaleString();
      completedTasks = [taskToComplete, ...completedTasks];
      tasks = tasks.filter(t => t.id !== taskId);
    }
    saveTasks();
  }

  function editTask(taskId) {
    tasks = tasks.map(task =>
      task.id === taskId ? { ...task, isEditing: true } : task
    );
  }

  function saveEdit(taskId, newContent) {
    tasks = tasks.map(task =>
      task.id === taskId ? { ...task, content: newContent, isEditing: false } : task
    );
    saveTasks();
  }

  function cancelEdit(taskId) {
    tasks = tasks.map(task =>
      task.id === taskId ? { ...task, isEditing: false } : task
    );
  }

  function saveTasks() {
    localStorage.setItem('tasks', JSON.stringify(tasks));
    localStorage.setItem('completedTasks', JSON.stringify(completedTasks));
  }
  function deleteTask(taskId) {
    completedTasks = completedTasks.filter(t => t.id !== taskId);
    saveTasks();
  }
</script>

<div class="tool-container">
  <div class="input-group">
    <input
      type="text"
      class="input"
      placeholder="添加新的待办事项"
      bind:value={newTask}
      on:keydown={e => e.key === 'Enter' && addTask()}
    />
    <button class="btn primary" on:click={addTask}>添加</button>
  </div>

  <div class="task-list">
    <h3>待办事项</h3>
    {#if tasks.length === 0}
      <p class="empty-tip">暂无待办事项</p>
    {/if}
    {#each tasks as task (task.id)}
      <div class="task-item">
        <input
          type="checkbox"
          class="task-checkbox"
          on:change={() => toggleTaskCompletion(task.id, false)}
        />
        {#if task.isEditing}
          <input
            type="text"
            class="input task-edit-input"
            bind:value={task.content}
            on:keydown={e => {
              if (e.key === 'Enter') saveEdit(task.id, task.content);
              if (e.key === 'Escape') cancelEdit(task.id);
            }}
            on:blur={() => saveEdit(task.id, task.content)}
          />
        {:else}
          <span class="task-content">{task.content}</span>
        {/if}

        <div class="task-actions">
          <span class="task-time">{task.createTime}</span>
          {#if !task.isEditing}
            <button class="btn" on:click={() => editTask(task.id)}>编辑</button>
          {/if}
        </div>
      </div>
    {/each}
  </div>

  <div class="timeline">
    <h3>已完成事项</h3>
    {#if completedTasks.length === 0}
      <p class="empty-tip">暂无已完成事项</p>
    {/if}
    {#each completedTasks as task (task.id)}
      <div class="timeline-item">
        <div class="timeline-dot completed"></div>
        <div class="timeline-content">
          <div class="task-content completed-task">{task.content}</div>
          <div class="timeline-time">
            <span>创建于: {task.createTime}</span>
            <span>完成于: {task.completeTime}</span>
          </div>
          <div class="task-actions right-actions">
            <button class="btn" on:click={() => toggleTaskCompletion(task.id, true)}>撤销</button>
            <button class="btn danger-btn" on:click={() => deleteTask(task.id)}>删除</button>
          </div>
        </div>
      </div>
    {/each}
  </div>
</div>

<style>
  .task-list {
    margin-top: 24px;
  }

  .task-checkbox {
    margin-right: 10px;
    transform: scale(1.2);
  }

  .task-edit-input {
    flex: 1;
    margin-right: 16px;
    padding: 8px;
  }

  .completed-task {
    text-decoration: line-through;
    color: #999;
  }

  .reverse-btn {
    margin-top: 8px;
  }

  .task-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 12px;
    border: 1px solid #e8e8e8;
    border-radius: 4px;
    margin-bottom: 8px;
    background: white;
    transition: all 0.2s ease;
  }

  .task-item:hover {
    border-color: #40a9ff;
    box-shadow: 0 2px 8px rgba(24, 144, 255, 0.1);
  }

  .task-content {
    flex: 1;
    margin-right: 16px;
    text-align: left; /* Ensure left alignment */
  }

  .task-actions {
    display: flex;
    align-items: center;
    gap: 16px;
  }

  .task-time {
    color: #999;
    font-size: 12px;
  }

  .timeline {
    margin-top: 32px;
    padding-top: 16px;
    border-top: 1px solid #e8e8e8;
  }

  .timeline-item {
    position: relative;
    padding-left: 20px;
    margin-bottom: 16px;
  }

  .timeline-dot {
    position: absolute;
    left: 0;
    top: 8px;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #1890ff;
  }

  .timeline-dot.completed {
    background: #52c41a; /* Green for completed tasks */
  }

  .timeline-content {
    background: #f5f7fa;
    padding: 12px;
    border-radius: 4px;
  }

  .timeline-time {
    margin-top: 8px;
    color: #999;
    font-size: 12px;
    display: flex;
    gap: 16px;
  }

  .empty-tip {
    color: #999;
    text-align: center;
    padding: 16px;
  }

  h3 {
    margin: 0 0 16px 0;
    color: #2c3e50;
  }

  .right-actions {
    display: flex;
    justify-content: flex-end;
    gap: 12px;
    margin-top: 8px;
  }

  .danger-btn {
    background-color: #ff4d4f;
    color: white;
    border: none;
  }

  .danger-btn:hover {
    background-color: #d9363e;
  }
</style>
