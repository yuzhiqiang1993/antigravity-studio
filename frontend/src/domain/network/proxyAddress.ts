import { isValidTcpPort } from '../../utils/gatewayPort.ts';

/** 表单共用地址校验。端口文本解析和继承模式由各自调用方处理。 */
export function validateProxyAddress(host: string, port: number) {
  const trimmedHost = host.trim();
  return {
    trimmedHost,
    isHostEmpty: !trimmedHost,
    isHostFormatInvalid: trimmedHost.includes('/'),
    isPortValid: isValidTcpPort(port),
  };
}
