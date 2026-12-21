// The schedule must only offer the repository entry point authorized by the server.
export default function isSystemCheck(tpl) {
  return tpl.playbook === 'playbooks/inspection.yml'
    && !tpl.runner_tag && !tpl.allow_override_args_in_task
    && !!tpl.task_params?.allow_override_limit && !tpl.task_params.allow_override_inventory;
}
