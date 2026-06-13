interface Props { title: string }

export default function Placeholder({ title }: Props) {
  return (
    <div className="flex items-center justify-center h-full text-gray-400">
      <div className="text-center">
        <p className="text-2xl font-light">{title}</p>
        <p className="text-sm mt-1">Coming soon</p>
      </div>
    </div>
  )
}
