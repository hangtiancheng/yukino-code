interface DependencyNode {
  id: string;
  blocks: readonly string[];
  blockedBy: readonly string[];
}

export function unresolvedTaskDependencies(
  task: DependencyNode,
  nodes: ReadonlyMap<string, { status: string }>,
): string[] {
  return task.blockedBy.filter((id) => nodes.get(id)?.status !== "completed");
}

export function validateTaskDependencies(
  nodes: Iterable<DependencyNode>,
): void {
  const tasks = new Map<
    string,
    { blocks: Set<string>; blockedBy: Set<string> }
  >();
  for (const task of nodes) {
    if (tasks.has(task.id)) {
      throw new Error(`Duplicate task ID: ${task.id}`);
    }
    const blocks = new Set(task.blocks);
    const blockedBy = new Set(task.blockedBy);
    if (
      blocks.size !== task.blocks.length ||
      blockedBy.size !== task.blockedBy.length
    ) {
      throw new Error(`Duplicate dependencies for task #${task.id}`);
    }
    tasks.set(task.id, { blocks, blockedBy });
  }
  const ready: string[] = [];
  for (const [taskId, task] of tasks) {
    if (!task.blockedBy.size) {
      ready.push(taskId);
    }
    for (const [ids, reciprocal] of [
      [task.blocks, "blockedBy"],
      [task.blockedBy, "blocks"],
    ] as const) {
      for (const id of ids) {
        if (id === taskId) {
          throw new Error(`Task #${id} cannot depend on itself`);
        }
        const other = tasks.get(id);
        if (!other) {
          throw new Error(`Unknown dependency: task #${id} does not exist`);
        }
        if (!other[reciprocal].has(taskId)) {
          throw new Error(
            `Inconsistent dependency between task #${taskId} and #${id}`,
          );
        }
      }
    }
  }
  for (const id of ready) {
    for (const child of tasks.get(id)?.blocks ?? []) {
      const blockers = tasks.get(child)?.blockedBy;
      if (blockers?.delete(id) && !blockers.size) {
        ready.push(child);
      }
    }
  }
  if (ready.length !== tasks.size) {
    throw new Error("Task dependencies contain a cycle");
  }
}
