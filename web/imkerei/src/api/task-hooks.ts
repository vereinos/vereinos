// Queries and writes of tasks (W3). Online only: without network the pages
// say so instead of listing them.
import { type QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { request } from '@/lib/api';
import type { HarvestTaskInput, Task, TaskChange } from '@/types';

const id = encodeURIComponent;

export const taskKeys = {
  all: ['tasks'] as const,
  open: ['tasks', 'open'] as const,
  settings: ['tasks', 'settings'] as const,
};

export const taskApi = {
  open: () => request<Task[]>('GET', '/api/tasks?apiaryId=all&status=open'),
  update: (taskId: string, change: TaskChange) => request<Task>('PATCH', `/api/tasks/${id(taskId)}`, change),
  createHarvestTask: (input: HarvestTaskInput) => request<Task>('POST', '/api/tasks', input),
  settings: () => request<{ notify: boolean }>('GET', '/api/tasks/settings'),
  putSettings: (notify: boolean) => request<{ notify: boolean }>('PUT', '/api/tasks/settings', { notify }),
};

/** The open tasks of every apiary the person reaches, earliest due first; one query for all pages. */
export function useOpenTasks(enabled = true) {
  return useQuery({ queryKey: taskKeys.open, queryFn: taskApi.open, enabled });
}

/** Puts the changed task into the open list at once (closed ones leave it), then asks the module again. */
function applyChange(qc: QueryClient, t: Task) {
  qc.setQueryData<Task[]>(taskKeys.open, (list) => {
    if (!list) return list;
    const rest = list.filter((x) => x.id !== t.id);
    if (t.status !== 'OPEN') return rest;
    return [...rest, t].sort((a, b) => a.dueDate.localeCompare(b.dueDate) || a.hiveName.localeCompare(b.hiveName));
  });
  return qc.invalidateQueries({ queryKey: taskKeys.open });
}

export function useUpdateTask() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ taskId, change }: { taskId: string; change: TaskChange }) => taskApi.update(taskId, change),
    onSuccess: (t) => applyChange(qc, t),
  });
}

/** Adds the chosen follow-ups of a harvest, one call each. */
export function useCreateHarvestTasks() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (inputs: HarvestTaskInput[]) => Promise.all(inputs.map((x) => taskApi.createHarvestTask(x))),
    onSuccess: () => qc.invalidateQueries({ queryKey: taskKeys.open }),
  });
}

export function useTaskSettings(enabled = true) {
  return useQuery({ queryKey: taskKeys.settings, queryFn: taskApi.settings, enabled });
}

export function usePutTaskSettings() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (notify: boolean) => taskApi.putSettings(notify),
    onSuccess: (s) => qc.setQueryData(taskKeys.settings, s),
  });
}
