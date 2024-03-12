export interface StringRowProps {
  readonly label: string;
  readonly value?: string;
}

export function StringRow({ label, value }: StringRowProps) {
  return (
    <tr>
      <td>{label}:</td>
      <td>{value || ''}</td>
    </tr>
  );
}
