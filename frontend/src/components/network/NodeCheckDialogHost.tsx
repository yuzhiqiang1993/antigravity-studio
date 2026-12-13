import React from 'react';
import { useNodeCheckStore } from '../../stores/useNodeCheckStore';
import { NodeCheckDialog } from './NodeCheckDialog';

/** 全局本机线路体检弹窗宿主：侧栏网络入口与设置页卡片共用同一个弹窗和后台任务状态。 */
export const NodeCheckDialogHost: React.FC = () => {
  const dialogOpen = useNodeCheckStore((state) => state.dialogOpen);
  const closeDialog = useNodeCheckStore((state) => state.closeDialog);
  if (!dialogOpen) return null;
  return <NodeCheckDialog onDismiss={closeDialog} />;
};
