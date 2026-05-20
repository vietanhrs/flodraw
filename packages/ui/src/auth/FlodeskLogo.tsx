const LOGO_LETTERS = [...'flodesk']

interface FlodeskLogoProps {
  className?: string
  to?: string
}

export const FlodeskLogo = ({ className, to = '/' }: FlodeskLogoProps) => {
  const classes = ['flodraw-logo', className].filter(Boolean).join(' ')

  return (
    <a href={to} aria-label="Flodesk homepage" className={classes}>
      {LOGO_LETTERS.map((letter, index) => (
        <span
          key={`${letter}-${index}`}
          className="flodraw-logo__letter"
          style={{ ['--flodraw-delay' as string]: `${index * 70}ms` }}
        >
          {letter}
        </span>
      ))}
    </a>
  )
}
