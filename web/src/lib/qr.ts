import QRCode from 'qrcode';

/** A QR code for some text, as an inline SVG (black squares on white, with a quiet border). */
export function qrSvg(text: string): Promise<string> {
  return QRCode.toString(text, { type: 'svg', margin: 2, errorCorrectionLevel: 'M', color: { dark: '#000000', light: '#ffffff' } });
}
