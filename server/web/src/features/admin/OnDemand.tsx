import { Trans } from "@lingui/react/macro";
import type { TaskRequestGroup } from "@/api/schemas";
import { Section } from "@/components/Section";
import { AdminCell, AdminTable, AdminTableRow } from "./AdminPage";
import { StopButton } from "./TaskButtons";
import { TaskProgress } from "./TaskProgress";
import { useAdminLabels } from "./useAdminLabels";

export function OnDemand({ activities }: { activities: TaskRequestGroup[] }) {
  const { requestName } = useAdminLabels();
  if (!activities.length) return null;
  return (
    <Section title={<Trans>On demand</Trans>}>
      <AdminTable columns={["", "w-78", "w-27"]}>
        {activities.map((activity) => (
          <AdminTableRow key={activity.libraryId ?? activity.taskId} part="task">
            <AdminCell>
              <span className="block truncate" title={requestName(activity)}>
                {requestName(activity)}
              </span>
            </AdminCell>
            <AdminCell kind="progress">
              <TaskProgress task={activity} />
            </AdminCell>
            <AdminCell kind="action">
              {activity.stoppable && <StopButton task={activity} className="w-20 whitespace-nowrap" />}
            </AdminCell>
          </AdminTableRow>
        ))}
      </AdminTable>
    </Section>
  );
}
