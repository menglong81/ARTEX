"use client";

import * as React from "react";

import { Loader2Icon, NetworkIcon, RefreshCwIcon, TriangleAlertIcon, XIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { api } from "@/lib/api";
import type { Credential, IntranetTopology, ShellSession, Task, TunnelInfo } from "@/lib/types";
import { cn } from "@/lib/utils";

import { CredsTab } from "./_components/creds-tab";
import { SessionWorkbench } from "./_components/session-workbench";
import { type HostFilter, SessionsTab } from "./_components/sessions-tab";
import { TopologyGraph } from "./_components/topology-graph";
import { TunnelsTab } from "./_components/tunnels-tab";

const SESSIONS_POLL_MS = 10_000;

export default function IntranetPage() {
  const [topology, setTopology] = React.useState<IntranetTopology | null>(null);
  const [sessions, setSessions] = React.useState<ShellSession[]>([]);
  const [tunnels, setTunnels] = React.useState<TunnelInfo[]>([]);
  const [credentials, setCredentials] = React.useState<Credential[]>([]);
  const [loadingTopology, setLoadingTopology] = React.useState(true);
  const [loadingSessions, setLoadingSessions] = React.useState(true);
  const [loadingTunnels, setLoadingTunnels] = React.useState(true);
  const [loadingCreds, setLoadingCreds] = React.useState(true);

  // 台账加载失败时记录错误文本（key = 台账名）。此前四个 load 都是静默吞错：
  // 后端 500 时页面看起来和"没有数据"一模一样，操作者无法区分"确实为空"和
  // "读取失败"（一次 jwt.key 变更导致的解密失败就被当成了"暂无会话"）。
  const [loadErrors, setLoadErrors] = React.useState<Record<string, string>>({});
  const setLoadError = React.useCallback((key: string, msg: string | null) => {
    setLoadErrors((cur) => {
      if (msg === null) {
        if (!(key in cur)) return cur;
        const next = { ...cur };
        delete next[key];
        return next;
      }
      if (cur[key] === msg) return cur;
      return { ...cur, [key]: msg };
    });
  }, []);
  const errorKeys = Object.keys(loadErrors);
  const describeError = (e: unknown) => (e instanceof Error && e.message ? e.message : String(e ?? "未知错误"));

  const [tab, setTab] = React.useState("sessions");
  const [hostFilter, setHostFilter] = React.useState<HostFilter | null>(null);
  const [workbenchSession, setWorkbenchSession] = React.useState<ShellSession | null>(null);

  // 任务过滤:"all" = 全局视图(后端不传 task_id);四个台账 + 拓扑共用同一选择。
  const [taskId, setTaskId] = React.useState("all");
  const [tasks, setTasks] = React.useState<Task[]>([]);
  const taskParam = taskId === "all" ? undefined : taskId;

  React.useEffect(() => {
    api
      .tasks()
      .then((r) => setTasks(r.tasks))
      .catch(() => {
        /* 任务列表拉取失败不阻塞台账 */
      });
  }, []);

  const loadTopology = React.useCallback(() => {
    setLoadingTopology(true);
    api
      .intranetTopology(taskParam)
      .then((t) => {
        setLoadError("拓扑", null);
        setTopology(t);
      })
      .catch((e: unknown) => {
        /* 保留上一次数据，但把错误显示出来 */
        setLoadError("拓扑", describeError(e));
      })
      .finally(() => setLoadingTopology(false));
  }, [taskParam, setLoadError]);

  // 会话列表 10s 轮询；签名相同则跳过 setState，避免打开工作台时无谓重渲染。
  const sigRef = React.useRef("");
  const loadSessions = React.useCallback(
    (initial = false) => {
      if (initial) setLoadingSessions(true);
      api
        .shellSessions(taskParam)
        .then((items) => {
          setLoadError("会话", null);
          const sig = JSON.stringify(items);
          if (sig !== sigRef.current) {
            sigRef.current = sig;
            setSessions(items);
          }
        })
        .catch((e: unknown) => {
          /* 保留上一次数据，但把错误显示出来 */
          setLoadError("会话", describeError(e));
        })
        .finally(() => initial && setLoadingSessions(false));
    },
    [taskParam, setLoadError],
  );

  const loadTunnels = React.useCallback(() => {
    setLoadingTunnels(true);
    api
      .tunnels(taskParam)
      .then((t) => {
        setLoadError("隧道", null);
        setTunnels(t);
      })
      .catch((e: unknown) => {
        /* 保留上一次数据，但把错误显示出来 */
        setLoadError("隧道", describeError(e));
      })
      .finally(() => setLoadingTunnels(false));
  }, [taskParam, setLoadError]);

  const loadCreds = React.useCallback(() => {
    setLoadingCreds(true);
    api
      .credentials(taskParam)
      .then((c) => {
        setLoadError("凭据", null);
        setCredentials(c);
      })
      .catch((e: unknown) => {
        /* 保留上一次数据，但把错误显示出来 */
        setLoadError("凭据", describeError(e));
      })
      .finally(() => setLoadingCreds(false));
  }, [taskParam, setLoadError]);

  React.useEffect(() => {
    loadTopology();
    loadTunnels();
    loadCreds();
    sigRef.current = ""; // 切换任务后强制刷新会话列表
    loadSessions(true);
    const timer = setInterval(() => loadSessions(), SESSIONS_POLL_MS);
    return () => clearInterval(timer);
  }, [loadTopology, loadTunnels, loadCreds, loadSessions]);

  const refreshAll = () => {
    loadTopology();
    loadTunnels();
    loadCreds();
    sigRef.current = "";
    loadSessions(true);
  };

  // 拓扑节点点击 → 切到「会话」Tab 并按该主机过滤。
  const onSelectHost = React.useCallback(
    (nodeId: string) => {
      const node = topology?.nodes.find((n) => n.id === nodeId);
      setHostFilter({ id: nodeId, ip: node?.ip ?? "" });
      setTab("sessions");
    },
    [topology],
  );

  // 轮询刷新后，工作台下那条会话可能已被删除/状态变化：同步最新记录。
  React.useEffect(() => {
    setWorkbenchSession((cur) => {
      if (!cur) return cur;
      return sessions.find((s) => s.id === cur.id) ?? cur;
    });
  }, [sessions]);

  const aliveSessions = sessions.filter((s) => s.status === "alive").length;

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      {/* Header */}
      <div className="flex items-center justify-between gap-4">
        <div className="flex items-center gap-2">
          <NetworkIcon className="h-5 w-5 text-muted-foreground" />
          <h1 className="text-xl font-semibold tracking-tight">内网作战</h1>
          <Badge variant="secondary" className="tabular-nums">
            会话 {aliveSessions}/{sessions.length}
          </Badge>
          <Badge variant="secondary" className="tabular-nums">
            隧道 {tunnels.length}
          </Badge>
          <Badge variant="secondary" className="tabular-nums">
            凭据 {credentials.length}
          </Badge>
        </div>
        <div className="flex items-center gap-2">
          {/* 任务过滤:照 findings 页下拉范式;选中值同时作用于拓扑与三台账(含 10s 轮询)。 */}
          <Select value={taskId} onValueChange={setTaskId}>
            <SelectTrigger size="sm" className="w-48">
              <SelectValue placeholder="任务" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">全部任务</SelectItem>
              {tasks.map((t) => {
                const id = String(t.id);
                const label = t.name || t.description || `任务 #${id}`;
                return (
                  <SelectItem key={id} value={id}>
                    <span className="max-w-[14rem] truncate" title={label}>
                      {label}
                    </span>
                  </SelectItem>
                );
              })}
            </SelectContent>
          </Select>
          <Button variant="outline" size="sm" className="h-8 gap-1" onClick={refreshAll}>
            <RefreshCwIcon className={cn("size-3.5", loadingTopology && "animate-spin")} />
            刷新
          </Button>
        </div>
      </div>

      {/* 台账读取失败：明确显示而不是让空列表冒充"没有数据" */}
      {errorKeys.length > 0 && (
        <div
          role="alert"
          className="flex items-start gap-3 rounded-lg border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm"
        >
          <TriangleAlertIcon className="mt-0.5 size-4 shrink-0 text-destructive" />
          <div className="min-w-0 flex-1 space-y-1">
            <div className="font-medium text-destructive">
              部分台账读取失败，下方显示的可能是旧数据或不完整的数据
            </div>
            {errorKeys.map((k) => (
              <div key={k} className="break-all text-muted-foreground">
                <span className="font-medium">{k}：</span>
                {loadErrors[k]}
              </div>
            ))}
            <div className="text-muted-foreground">
              若提示"解密失败"或"密钥不匹配"，通常是 data/jwt.key 被重新生成，旧记录需删除后重新登记。
            </div>
          </div>
          <Button
            variant="ghost"
            size="icon"
            className="size-7 shrink-0"
            aria-label="关闭错误提示"
            onClick={() => setLoadErrors({})}
          >
            <XIcon className="size-4" />
          </Button>
        </div>
      )}

      {/* 上半部：内网拓扑 */}
      <Card>
        <CardContent className="p-0">
          <div className="h-[42vh] w-full overflow-hidden rounded-xl">
            <TopologyGraph
              data={topology}
              loading={loadingTopology}
              onRefresh={loadTopology}
              onSelectHost={onSelectHost}
            />
          </div>
        </CardContent>
      </Card>

      {/* 下半部：会话 / 隧道 / 凭据 */}
      <Tabs value={tab} onValueChange={setTab} className="flex min-h-0 flex-1 flex-col gap-0">
        <TabsList className="w-fit">
          <TabsTrigger value="sessions">会话</TabsTrigger>
          <TabsTrigger value="tunnels">隧道</TabsTrigger>
          <TabsTrigger value="creds">凭据</TabsTrigger>
        </TabsList>
        <TabsContent value="sessions" className="flex min-h-0 flex-1 flex-col pt-2">
          <SessionsTab
            sessions={sessions}
            loading={loadingSessions}
            hostFilter={hostFilter}
            onClearHostFilter={() => setHostFilter(null)}
            onOpenWorkbench={setWorkbenchSession}
            onChanged={() => {
              sigRef.current = "";
              loadSessions(true);
              loadTopology();
            }}
          />
        </TabsContent>
        <TabsContent value="tunnels" className="flex min-h-0 flex-1 flex-col pt-2">
          <TunnelsTab
            tunnels={tunnels}
            loading={loadingTunnels}
            onRefresh={() => {
              loadTunnels();
              loadTopology();
            }}
          />
        </TabsContent>
        <TabsContent value="creds" className="flex min-h-0 flex-1 flex-col pt-2">
          {loadingCreds && credentials.length === 0 ? (
            <div className="py-12 text-center">
              <Loader2Icon className="mx-auto h-5 w-5 animate-spin text-muted-foreground" />
            </div>
          ) : (
            <CredsTab credentials={credentials} loading={loadingCreds} />
          )}
        </TabsContent>
      </Tabs>

      <SessionWorkbench
        session={workbenchSession}
        onOpenChange={(o) => !o && setWorkbenchSession(null)}
        onDeleted={() => {
          sigRef.current = "";
          loadSessions(true);
          loadTopology();
        }}
      />
    </div>
  );
}
